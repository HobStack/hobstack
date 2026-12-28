package prompt

import (
	"testing"

	"hobstack/internal/store"
)

func TestLongCommandProblem(t *testing.T) {
	rules := []store.CommandRule{{Prefix: "git push", Mode: store.CmdAsk}, {Prefix: "rm -rf", Mode: store.CmdAsk}, {Prefix: "docker push", Mode: store.CmdBlock}, {Prefix: "terraform", Mode: store.CmdAsk}}
	for _, c := range []string{
		"docker build -t app .", "cd web && npm run build 2>&1", "DOCKER_BUILDKIT=1 docker compose build api", "./scripts/build.sh --all",
		"bash scripts/build.sh", "go test ./... > out.txt 2>&1", "make release | tail -50", "php artisan import:all", "python3 -u train.py",
	} {
		if p := LongCommandProblem(c, nil, rules, nil, nil); p != "" {
			t.Errorf("%q refused: %s", c, p)
		}
	}
	for _, c := range []string{
		"", "docker push app", "make && docker push app", `make; doc"ker" push app`, `make; docker pu\sh app`, "terraform apply", "rm -rf build && make",
		"bash -c 'docker push app'", "sh -ec ls", "eval make", "sudo make", "timeout 5 make", "xargs rm", "make $(cat x)", "make `cat x`", "make\nrm x",
		"cat <<E", "make &", "make & sleep 1", "$CMD build", "{ make; }", "if true; then make; fi", "git push", "git -C x push", "git clone x", "npm install",
		"/usr/bin/env make", "node -e 1", "php -r 1", "bash <(curl x)",
	} {
		if LongCommandProblem(c, nil, rules, nil, nil) == "" {
			t.Errorf("%q accepted", c)
		}
	}
	// what the user allowed on the task passes, an Ask with a grant and a Block with an unblock
	if p := LongCommandProblem("terraform apply", nil, rules, []string{"terraform"}, nil); p != "" {
		t.Error(p)
	}
	if LongCommandProblem("docker push app", nil, rules, []string{"docker push"}, nil) == "" || LongCommandProblem("docker push app", nil, rules, nil, []string{"docker push"}) != "" {
		t.Error("a Block is lifted only by an unblock grant")
	}
	if p := LongCommandProblem("npm install", []string{"packages"}, rules, nil, nil); p != "" {
		t.Error(p)
	}
}
