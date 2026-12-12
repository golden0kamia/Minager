package auth

import "testing"

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct horse battery")
	if err != nil {
		t.Fatal(err)
	}
	if !VerifyPassword("correct horse battery", h) {
		t.Fatal("bon mot de passe refusé")
	}
	if VerifyPassword("wrong", h) {
		t.Fatal("mauvais mot de passe accepté")
	}
	if VerifyPassword("x", "$bcrypt$nope") {
		t.Fatal("hash invalide accepté")
	}
}

func TestAtLeast(t *testing.T) {
	cases := []struct {
		role, min string
		want      bool
	}{
		{RoleAdmin, RoleModerator, true},
		{RoleModerator, RoleModerator, true},
		{RoleViewer, RoleModerator, false},
		{RoleModerator, RoleAdmin, false},
		{"", RoleViewer, false},
		{RoleAdmin, "bogus", false},
	}
	for _, c := range cases {
		if got := AtLeast(c.role, c.min); got != c.want {
			t.Errorf("AtLeast(%q,%q)=%v", c.role, c.min, got)
		}
	}
}
