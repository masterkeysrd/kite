//go:build (darwin || linux) && (amd64 || arm64 || ppc64 || ppc64le || s390x || riscv64 || loong64)

package vulkan

import (
	"errors"
	"runtime"
	"unsafe"
)

// noTimeout disables the wait deadline on vkWaitForFences.
const noTimeout = ^uint64(0)

// commandBuffers owns the pool and the single primary command buffer the driver records
// into. One buffer is enough: submissions are serialised by the frame fence and each
// recording starts from an explicit reset.
type commandBuffers struct {
	pool      uintptr
	buffer    uintptr
	recording bool

	// Reusable per-frame call structs, kept on this heap-allocated commandBuffers so recording
	// and submitting a frame never escapes fresh Vulkan structs.
	beginInfo  commandBufferBeginInfo
	passBegin  renderPassBeginInfo
	clearColor clearValue
	submit     submitInfo
	submitCmds [1]uintptr
	waitSems   [1]uintptr
	waitStages [1]uint32
	signalSems [1]uintptr
}

func (d *device) newCommandBuffers(a *api) (*commandBuffers, error) {
	poolInfo := commandPoolCreateInfo{
		SType:            structureTypeCommandPoolCreateInfo,
		Flags:            commandPoolCreateResetCommandBufferBit,
		QueueFamilyIndex: d.queueFamily,
	}
	c := &commandBuffers{
		beginInfo: commandBufferBeginInfo{
			SType: structureTypeCommandBufferBeginInfo,
			Flags: commandBufferUsageOneTimeSubmitBit,
		},
	}
	if err := resultError("vkCreateCommandPool",
		a.createCommandPool(d.logical, &poolInfo, 0, &c.pool)); err != nil {
		return nil, err
	}
	allocateInfo := commandBufferAllocateInfo{
		SType:              structureTypeCommandBufferAllocateInfo,
		CommandPool:        c.pool,
		Level:              commandBufferLevelPrimary,
		CommandBufferCount: 1,
	}
	if err := resultError("vkAllocateCommandBuffers",
		a.allocCommandBuffers(d.logical, &allocateInfo, &c.buffer)); err != nil {
		a.destroyCommandPool(d.logical, c.pool, 0)
		c.pool = 0
		return nil, err
	}
	return c, nil
}

// begin starts recording a fresh command buffer.
func (c *commandBuffers) begin(a *api) error {
	if c.buffer == 0 {
		return errors.New("vulkan: command buffer unavailable")
	}
	if err := resultError("vkResetCommandBuffer", a.resetCommandBuffer(c.buffer, 0)); err != nil {
		return err
	}
	if err := resultError("vkBeginCommandBuffer", a.beginCommandBuffer(c.buffer, &c.beginInfo)); err != nil {
		return err
	}
	c.recording = true
	return nil
}

// end finishes recording.
func (c *commandBuffers) end(a *api) error {
	if !c.recording {
		return nil
	}
	c.recording = false
	return resultError("vkEndCommandBuffer", a.endCommandBuffer(c.buffer))
}

func (c *commandBuffers) destroy(a *api, d *device) {
	if c == nil || a == nil || d == nil || d.logical == 0 {
		return
	}
	if c.buffer != 0 {
		a.freeCommandBuffers(d.logical, c.pool, 1, &c.buffer)
		c.buffer = 0
	}
	if c.pool != 0 {
		a.destroyCommandPool(d.logical, c.pool, 0)
		c.pool = 0
	}
	c.recording = false
}

// frameFence serialises the driver with the queue. The driver keeps at most one submission in
// flight, so a single fence is enough and removes any slot bookkeeping.
type frameFence struct {
	device uintptr
	handle uintptr
	// pending is true once a submission has been made against this fence and not yet waited
	// on. Waiting on an unsignalled fence nobody submitted would block forever, and
	// submitting one that is already signalled is an error, so both paths are gated on it.
	pending bool
}

func newFrameFence(a *api, d *device) (*frameFence, error) {
	// Unsignalled: vkQueueSubmit refuses a fence that is already signalled, and the pending
	// flag is what keeps a wait before the first submission from blocking.
	info := fenceCreateInfo{SType: structureTypeFenceCreateInfo}
	f := &frameFence{device: d.logical}
	if err := resultError("vkCreateFence", a.createFence(d.logical, &info, 0, &f.handle)); err != nil {
		return nil, err
	}
	return f, nil
}

// wait blocks until the queue has finished the submission the fence was signalled with, then
// resets it for the next one. It returns immediately when nothing is in flight.
func (f *frameFence) wait(a *api) error {
	if !f.pending {
		return nil
	}
	f.pending = false
	if err := resultError("vkWaitForFences",
		a.waitForFences(f.device, 1, &f.handle, vkTrue, noTimeout)); err != nil {
		return err
	}
	return resultError("vkResetFences", a.resetFences(f.device, 1, &f.handle))
}

// markPending records that a submission has been made against this fence.
func (f *frameFence) markPending() { f.pending = true }

// submitAndWait records nothing itself: it submits the already-ended command buffer and waits
// for completion. Transfers and atlas uploads use this, because the staging memory they read
// must not be reused until the copy has run.
func submitAndWait(d *device, a *api, c *commandBuffers, fence *frameFence) error {
	if err := c.end(a); err != nil {
		return err
	}
	c.submitCmds[0] = c.buffer
	c.submit = submitInfo{
		SType:              structureTypeSubmitInfo,
		CommandBufferCount: 1,
		PCommandBuffers:    uintptr(unsafe.Pointer(&c.submitCmds[0])),
	}
	d.queueMu.Lock()
	result := a.queueSubmit(d.queue, 1, &c.submit, fence.handle)
	d.queueMu.Unlock()
	if err := resultError("vkQueueSubmit", result); err != nil {
		return err
	}
	runtime.KeepAlive(c)
	fence.markPending()
	return fence.wait(a)
}

// submitAsync submits an already-ended command buffer without waiting for it: the submission
// waits on waitSemaphore and signals signalSemaphore, which is how a presented frame is
// ordered against acquire and present. The caller must already have waited for the previous
// frame, because the command buffer and fence are reused.
func submitAsync(d *device, a *api, c *commandBuffers, fence *frameFence, waitSemaphore, signalSemaphore uintptr) error {
	if err := c.end(a); err != nil {
		return err
	}
	if signalSemaphore == 0 {
		return errors.New("vulkan: asynchronous submission needs a signal semaphore")
	}
	c.submitCmds[0] = c.buffer
	var waitCount uint32
	var waitPtr, stagePtr uintptr
	if waitSemaphore != 0 {
		c.waitSems[0] = waitSemaphore
		// Top-of-pipe is the earliest destination stage the spec allows and is correct here:
		// nothing in the submission may begin before the acquired image is ready.
		c.waitStages[0] = pipelineStageTopOfPipeBit
		waitCount = 1
		waitPtr = uintptr(unsafe.Pointer(&c.waitSems[0]))
		stagePtr = uintptr(unsafe.Pointer(&c.waitStages[0]))
	}
	c.signalSems[0] = signalSemaphore
	c.submit = submitInfo{
		SType:                structureTypeSubmitInfo,
		WaitSemaphoreCount:   waitCount,
		PWaitSemaphores:      waitPtr,
		PWaitDstStageMask:    stagePtr,
		CommandBufferCount:   1,
		PCommandBuffers:      uintptr(unsafe.Pointer(&c.submitCmds[0])),
		SignalSemaphoreCount: 1,
		PSignalSemaphores:    uintptr(unsafe.Pointer(&c.signalSems[0])),
	}
	d.queueMu.Lock()
	result := a.queueSubmit(d.queue, 1, &c.submit, fence.handle)
	d.queueMu.Unlock()
	if err := resultError("vkQueueSubmit", result); err != nil {
		return err
	}
	runtime.KeepAlive(c)
	fence.markPending()
	return nil
}

func (f *frameFence) destroy(a *api, d *device) {
	if f == nil || a == nil || d == nil || d.logical == 0 || f.handle == 0 {
		return
	}
	a.destroyFence(d.logical, f.handle, 0)
	f.handle = 0
	f.pending = false
}
