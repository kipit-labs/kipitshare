package files

import "syscall/js"

// kept is the room uploads leave free on a volume (library's reserve): the demo's memory needs none, so it comes on top.
const kept = 1 << 30

// Free is what the demo's file system, in the browser tab's memory, still takes (web/src/demo/files.ts).
func (v *Volume) Free() (int64, error) {
	return kept + int64(js.Global().Get("fs").Call("free").Float()), nil
}
