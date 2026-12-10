// Command kite-term is the terminal benchmark application. It renders the
// same scenarios as the GFX benchmark in examples/bench/kite-gfx on the term
// port, writing to the controlling terminal. READY and the frame timestamps
// leave through the -ready-fd descriptor and the -out file because stdout is
// the screen.
package main
