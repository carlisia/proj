package project

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"slices"
	"syscall"
	"testing"

	"golang.org/x/sys/unix"
)

// signed makes a note that has a mode, and returns it with its project.
func signed(t *testing.T, mode os.FileMode) (Project, string) {
	t.Helper()
	dir := filepath.Join(t.TempDir(), "P-001 x")
	readme := filepath.Join(dir, "README.md")
	write(t, readme, "---\nstatus: active\n---\n# X\n")
	if err := os.Chmod(readme, mode); err != nil {
		t.Fatal(err)
	}
	return Project{Dir: dir}, readme
}

// A note has the tags of a file manager after proj wrote it as before.
func TestWriteKeepsTheAttributes(t *testing.T) {
	p, readme := signed(t, 0o644)
	want := map[string]string{"user.xdg.tags": "urgent,home", "user.xdg.comment": "", "user.long": string(make([]byte, 2000))}
	for name, value := range want {
		if err := unix.Setxattr(readme, name, []byte(value), 0); err != nil {
			t.Skip("the disk has no attributes:", err)
		}
	}
	for _, status := range []string{Done, Waiting} {
		if err := p.SetStatus(status); err != nil {
			t.Fatal(err)
		}
		for name, value := range want {
			got := make([]byte, 4096)
			if n, err := unix.Getxattr(readme, name, got); err != nil || string(got[:n]) != value {
				t.Errorf("%s: %.20q, %v, want %.20q", name, got[:max(n, 0)], err, value)
			}
		}
	}
}

// The mode of a note with an access list shows what the list lets anyone do at most. Without the
// list, the group would have that.
func TestWriteKeepsTheAccessList(t *testing.T) {
	const (
		access           = "system.posix_acl_access"
		none             = 0xffffffff // the ID of an entry that names no one
		user, named      = 0x01, 0x02
		group, mask, all = 0x04, 0x10, 0x20
	)
	p, readme := signed(t, 0o600)
	list := binary.LittleEndian.AppendUint32(nil, 2) // the version
	for _, entry := range []struct {
		tag, may uint16
		id       uint32
	}{{user, 6, none}, {named, 6, 12345}, {group, 0, none}, {mask, 6, none}, {all, 0, none}} {
		list = binary.LittleEndian.AppendUint16(list, entry.tag)
		list = binary.LittleEndian.AppendUint16(list, entry.may)
		list = binary.LittleEndian.AppendUint32(list, entry.id)
	}
	if err := unix.Setxattr(readme, access, list, 0); err != nil {
		t.Skip("the disk has no access lists:", err)
	}
	if err := p.SetStatus(Done); err != nil {
		t.Fatal(err)
	}
	got := make([]byte, 1024)
	if n, err := unix.Getxattr(readme, access, got); err != nil || !slices.Equal(got[:n], list) {
		info, _ := os.Stat(readme)
		t.Errorf("the access list: %x, %v, want %x; the mode is %v", got[:max(n, 0)], err, list, info.Mode())
	}
}

// A note that a group shares stays that group's.
func TestWriteKeepsTheGroup(t *testing.T) {
	groups, err := os.Getgroups()
	if err != nil {
		t.Fatal(err)
	}
	at := slices.IndexFunc(groups, func(id int) bool { return id != os.Getgid() })
	if at < 0 {
		t.Skip("the user is in one group alone")
	}
	p, readme := signed(t, 0o660)
	if err := os.Chown(readme, -1, groups[at]); err != nil {
		t.Skip("the group cannot be given:", err)
	}
	if err := p.SetStatus(Done); err != nil {
		t.Fatal(err)
	}
	var now syscall.Stat_t
	if err := syscall.Stat(readme, &now); err != nil {
		t.Fatal(err)
	}
	if int(now.Gid) != groups[at] || now.Mode&0o777 != 0o660 {
		t.Errorf("the group is %d and the mode %o, want %d and 660", now.Gid, now.Mode&0o777, groups[at])
	}
}
