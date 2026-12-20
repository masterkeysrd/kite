# Terminal runtime

`runtime.Terminal` connects a terminal backend to the shared document loop and pipeline.
The loop owns DOM mutation and rendering. Background work posts tasks through `PostMacro`.

`Run` takes discrete input before scheduled tasks. It drains microtasks after each outermost
callback and task. At a rendering opportunity the loop delivers merged motion, summed wheel deltas
and the latest resize. It runs scroll steps, advances animations and runs a snapshot of
animation callbacks with a shared timestamp. The pipeline synchronizes the tree, resolves
styles, lays out fragments and paints the terminal surface. The target updates the hardware
cursor and calls `EndFrame`.

`Frame` steps the host explicitly for headless use. Input goes through the port synthesizer
and the shared event dispatch algorithm, using the host loop's callback scope and scratch buffers. Pointer hit tests use layout fragments; keyboard events target
the document's active element. The terminal owns sequential navigation, spatial navigation, caret movement and focus scopes.

With `Options.Inline`, the root uses the natural content height within the terminal viewport.
`InsertAbove` renders a separate node into scrollback above the active inline frame.
