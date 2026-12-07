package main

import (
	"fmt"
	"strings"

	"github.com/masterkeysrd/kite/internal/tools/codegen"
)

func renderWayland(pkgName string, ifaces []xmlInterface, buildTag, hint string) ([]byte, error) {
	known := make(map[string]bool, len(ifaces))
	for _, iface := range ifaces {
		known[iface.Name] = true
	}

	f := codegen.NewFile(pkgName, hint)
	if buildTag != "" {
		f.SetBuildTag(buildTag)
	}

	// Emit static wlInterface descriptor variables.
	f.Comment("Static Wayland interface descriptors pinned for C lifetime by initInterfaces.")
	f.P("var (")
	for _, iface := range ifaces {
		f.P(ifaceVarName(iface.Name), " wlInterface")
	}
	f.P(")")
	f.P()

	// Emit request opcode constants for every interface with requests.
	f.Comment("Wayland request opcodes derived from protocol XML order.")
	f.Const(func(c *codegen.ConstBlock) {
		for _, iface := range ifaces {
			for op, req := range iface.Requests {
				c.Value(opcodeConstName(iface.Name, req.Name), "uint32", op)
			}
		}
	})

	// Emit initInterfaces() populating every wlInterface's methods and events tables.
	f.Func(codegen.FuncSpec{Name: "initInterfaces"}, func() {
		f.P("set := func(iface *wlInterface, name string, version int32, methods, events []msgSpec) {")
		f.P("iface.Name = pinCString(name)")
		f.P("iface.Version = version")
		f.P("iface.Methods, iface.MethodCount = buildMessages(methods)")
		f.P("iface.Events, iface.EventCount = buildMessages(events)")
		f.P("}")
		f.P()

		for _, iface := range ifaces {
			f.P("set(&", ifaceVarName(iface.Name), ", ", fmt.Sprintf("%q", iface.Name), ", ", iface.Version, ",")
			if err := emitMsgList(f, iface.Requests, known); err != nil {
				panic(err)
			}
			if err := emitMsgList(f, iface.Events, known); err != nil {
				panic(err)
			}
			f.P(")")
		}
	})

	return f.Bytes()
}

func emitMsgList(f *codegen.File, msgs []xmlMessage, known map[string]bool) error {
	if len(msgs) == 0 {
		f.P("nil,")
		return nil
	}
	f.P("[]msgSpec{")
	for _, msg := range msgs {
		sig, types, err := waylandSignature(msg, known)
		if err != nil {
			return err
		}
		if len(types) == 0 {
			f.P("{", fmt.Sprintf("%q", msg.Name), ", ", fmt.Sprintf("%q", sig), ", nil},")
			continue
		}
		tParts := make([]string, len(types))
		for i, t := range types {
			if t == "" {
				tParts[i] = "nil"
			} else {
				tParts[i] = "&" + t
			}
		}
		f.P("{", fmt.Sprintf("%q", msg.Name), ", ", fmt.Sprintf("%q", sig), ", []*wlInterface{", strings.Join(tParts, ", "), "}},")
	}
	f.P("},")
	return nil
}
