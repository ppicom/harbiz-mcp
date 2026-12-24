package private

import (
	"errors"
	"fmt"
	"path/filepath"
	"testing"
	"unsafe"

	"golang.org/x/sys/windows"
)

func checkPrivateAccess(sd *windows.SECURITY_DESCRIPTOR, user *windows.SID, flags uint8) error {
	control, _, err := sd.Control()
	if err != nil {
		return err
	}
	if control&windows.SE_DACL_PROTECTED == 0 {
		return errors.New("parent permissions can propagate to this object")
	}
	acl, _, err := sd.DACL()
	if err != nil {
		return err
	}
	if acl == nil {
		return errors.New("unrestricted access")
	}
	if acl.AceCount != 1 {
		return fmt.Errorf("expected exactly one access entry, got %d", acl.AceCount)
	}
	var entry *windows.ACCESS_ALLOWED_ACE
	if err := windows.GetAce(acl, 0, &entry); err != nil {
		return err
	}
	if entry.Header.AceType != windows.ACCESS_ALLOWED_ACE_TYPE {
		return errors.New("expected an allow entry")
	}
	if entry.Header.AceFlags != flags {
		return fmt.Errorf("expected inheritance flags %#x, got %#x", flags, entry.Header.AceFlags)
	}
	const fileAllAccess = windows.STANDARD_RIGHTS_REQUIRED | windows.SYNCHRONIZE | 0x1ff
	if entry.Mask != fileAllAccess {
		return fmt.Errorf("expected full control, got mask %#x", entry.Mask)
	}
	trustee := (*windows.SID)(unsafe.Pointer(&entry.SidStart))
	if !trustee.IsValid() || !user.Equals(trustee) {
		return errors.New("entry does not grant access to the current user")
	}
	return nil
}

func TestWindowsPrivateAccess(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "archive.sqlite")
	if err := Directory(dir); err != nil {
		t.Fatal(err)
	}
	if err := EnsureFile(path); err != nil {
		t.Fatal(err)
	}
	user, err := windows.GetCurrentProcessToken().GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path string
		flags      uint8
	}{
		{"directory", dir, windows.OBJECT_INHERIT_ACE | windows.CONTAINER_INHERIT_ACE},
		{"file", path, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sd, err := windows.GetNamedSecurityInfo(tc.path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
			if err != nil {
				t.Fatal(err)
			}
			if err := checkPrivateAccess(sd, user.User.Sid, tc.flags); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestWindowsAccessPolicy(t *testing.T) {
	system, err := windows.StringToSid("S-1-5-18")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, descriptor string
		wantPrivate      bool
	}{
		{"alias", "D:P(A;;FA;;;SY)", true},
		{"numeric", "D:P(A;;FA;;;S-1-5-18)", true},
		{"everyone", "D:P(A;;FA;;;WD)", false},
		{"extra reader", "D:P(A;;FA;;;SY)(A;;FR;;;WD)", false},
		{"deny", "D:P(D;;FA;;;SY)", false},
		{"read only", "D:P(A;;FR;;;SY)", false},
		{"unprotected", "D:(A;;FA;;;SY)", false},
		{"inheritable file", "D:P(A;OICI;FA;;;SY)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			sd, err := windows.SecurityDescriptorFromString(tc.descriptor)
			if err != nil {
				t.Fatal(err)
			}
			if err := checkPrivateAccess(sd, system, 0); (err == nil) != tc.wantPrivate {
				t.Fatalf("expected private=%t, got error %v", tc.wantPrivate, err)
			}
		})
	}
}
