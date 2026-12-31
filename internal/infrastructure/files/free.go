//go:build !js

package files

import "syscall"

func (v *Volume) Free() (int64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(v.dir, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * st.Bsize, nil // Linux's Statfs_t: the image and CI run Linux
}
