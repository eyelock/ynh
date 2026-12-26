package resolver

import "testing"

// Under FetchEachRemoteOnce a second EnsureRepo answers from the first and
// sees nothing newer; once stopped, it fetches again.
func TestFetchEachRemoteOnce(t *testing.T) {
	t.Setenv("YNH_HOME", t.TempDir())
	src := t.TempDir()
	runGit(t, src, "init")
	runGit(t, src, "config", "user.email", "test@test.com")
	runGit(t, src, "config", "user.name", "Test")
	runGit(t, src, "commit", "--allow-empty", "-m", "v1")
	url := "file://" + src

	stop := FetchEachRemoteOnce()
	first, err := EnsureRepo(url, "")
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, src, "commit", "--allow-empty", "-m", "v2")
	again, err := EnsureRepo(url, "")
	if err != nil {
		t.Fatal(err)
	}
	if again.SHA != first.SHA || again.Changed || again.Cloned {
		t.Errorf("second call = %+v, want %s, neither cloned nor changed", again, first.SHA)
	}

	stop()
	after, err := EnsureRepo(url, "")
	if err != nil {
		t.Fatal(err)
	}
	if after.SHA == first.SHA || !after.Changed {
		t.Errorf("after stop = %+v, want the new commit", after)
	}
}
