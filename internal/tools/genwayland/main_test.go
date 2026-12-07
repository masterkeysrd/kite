package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenWaylandEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	xmlSrc := `<?xml version="1.0" encoding="UTF-8"?>
<protocols>
  <protocol name="wayland">
    <interface name="wl_registry" version="1">
      <request name="bind">
        <arg name="name" type="uint"/>
        <arg name="id" type="new_id"/>
      </request>
      <event name="global">
        <arg name="name" type="uint"/>
        <arg name="interface" type="string"/>
        <arg name="version" type="uint"/>
      </event>
    </interface>
    <interface name="wl_surface" version="6">
      <request name="destroy" type="destructor"/>
      <request name="attach">
        <arg name="buffer" type="object" interface="wl_buffer" allow-null="true"/>
        <arg name="x" type="int"/>
        <arg name="y" type="int"/>
      </request>
      <request name="set_buffer_scale" since="3">
        <arg name="scale" type="int"/>
      </request>
    </interface>
    <interface name="wl_buffer" version="1">
      <request name="destroy" type="destructor"/>
      <event name="release"/>
    </interface>
  </protocol>
</protocols>
`
	if err := os.WriteFile(filepath.Join(tmp, "protocols.xml"), []byte(xmlSrc), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config{
		pkgDir:   tmp,
		pkgName:  "wayland",
		specFile: "protocols.xml",
		outFile:  "protocol_gen_linux.go",
		buildTag: "linux",
		check:    false,
	}
	changed, err := run(cfg)
	if err != nil {
		t.Fatalf("run failed: %v", err)
	}
	if len(changed) != 1 {
		t.Fatalf("expected 1 written file, got %v", changed)
	}

	raw, err := os.ReadFile(filepath.Join(tmp, "protocol_gen_linux.go"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)

	for _, want := range []string{
		"//go:build linux",
		"wlRegistryIface wlInterface",
		"wlSurfaceIface  wlInterface",
		"wlBufferIface   wlInterface",
		"wlRegistryOpBind          uint32 = 0",
		"wlSurfaceOpDestroy        uint32 = 0",
		"wlSurfaceOpAttach         uint32 = 1",
		"wlSurfaceOpSetBufferScale uint32 = 2",
		`{"bind", "usun", []*wlInterface{nil, nil, nil, nil}}`,
		`{"attach", "?oii", []*wlInterface{&wlBufferIface, nil, nil}}`,
		`{"set_buffer_scale", "3i", []*wlInterface{nil}}`,
		`{"release", "", nil}`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in generated output:\n%s", want, got)
		}
	}

	// Check mode reports zero drift.
	cfg.check = true
	changed, err = run(cfg)
	if err != nil {
		t.Fatalf("check failed: %v", err)
	}
	if len(changed) != 0 {
		t.Fatalf("expected 0 stale files, got %v", changed)
	}
}
