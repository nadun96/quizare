package auth

import (
	"testing"
	"time"
)

func TestActingEndsOnItsOwn(t *testing.T) {
	now := time.Now()
	until := now.Add(time.Minute)
	c := cachedSession{user: User{ID: "a", Role: RoleAdmin}, acting: User{ID: "t"}, actingUntil: &until}
	if u := c.seen(now); u.ID != "t" || u.Role != RoleTeacher || u.Acting == nil {
		t.Fatalf("seen = %+v, want the teacher", u)
	}
	if u := c.seen(until); u.ID != "a" || u.Acting != nil {
		t.Fatalf("after its time seen = %+v, want the admin", u)
	}
	c.user.Role = RoleTeacher // no longer an admin
	if u := c.seen(now); u.ID != "a" {
		t.Fatal("someone who isn't an admin acts as a teacher")
	}
}
