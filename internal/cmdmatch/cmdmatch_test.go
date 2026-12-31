package cmdmatch

import "testing"

func matches(command, rule string, strict bool) bool {
	for _, c := range Split(command, []string{"/w/app"}) {
		if c.Matches(rule, strict) {
			return true
		}
	}
	return false
}

func TestARuleMeansWhatTheCommandDoes(t *testing.T) {
	for _, c := range []struct {
		rule     string
		yes, not []string
	}{
		{"rm -rf", []string{
			"rm -rf src", "rm -r src", "rm -fr src", "rm -f -R src", "rm --recursive src", "/bin/rm -rf src", "cd x && rm -r src", `r\m -rf src`,
			`bash -c "rm -rf src"`, "sudo -u me rm -rf src", "ls | xargs -n 1 rm -rf", "env A=1 rm -rf src", "timeout -k 5 10 rm -rf src",
			"find . -name '*.go' -exec rm -rf {} +", `echo "$(rm -rf src)"`, "echo `rm -rf src`", "if true; then rm -rf src; fi",
			// not only files that can be made again
			"rm -rf node_modules src", "rm -rf ../dist", "rm -rf ~/dist", "rm -rf /", "rm -rf /tmp", "rm -rf /tmp/*", "rm -rf /tmp/$X", "rm -rf $D", "rm -rf *",
			"cd /etc && rm -rf build", "cd ../other && rm -rf dist", "rm -rf /w/other/dist", "(cd /tmp/x); rm -rf src", "rm -rf dist/../src",
		}, []string{
			"rm a.txt", "rm -f a.txt", "rm -- -r", "rmdir x", `git commit -m "no more rm -rf src"`, "git commit -m \"$(cat <<'EOF'\nnow (we) don't\n1) rm -rf src\nEOF\n)\"", "cat > n.md <<'EOF'\nrm -rf src `rm -rf src`\nEOF", "echo rm -rf src",
			"rm -rf node_modules", "rm -rf dist build/", "rm -r app/.nuxt", "rm -rf /w/app/web/dist/*", "cd web && rm -rf dist", "cd /w/app && rm -rf coverage",
			"rm -rf .scratch-build/x", "rm -rf /tmp/profile", "D=/tmp/x; mkdir $D; rm -rf \"$D\"", `D=$(mktemp -d) && rm -rf "$D"`, `D="$(mktemp -d)"; rm -rf ${D:?}/a`,
			"find . -name node_modules -exec rm -rf {} +", "docker exec app rm -rf /var/www/x",
		}},
		{"git push --force", []string{
			"git push --force", "git push -f origin main", "git push origin main --force", "git -C ../x push -uf", "git push --force-with-lease=main:abc origin main",
			"git push origin +main", "git -c a=b --no-pager push --mirror",
		}, []string{"git push", "git push -u origin main", "git push --follow-tags", "git commit -m 'git push --force'", "git pull --force"}},
		{"git push", []string{"git push", "git -C x push origin", "/usr/bin/git push -f"}, []string{"git pushx", "echo git push", "git stash push"}},
		{"git reset --hard", []string{"git reset --hard", "git reset HEAD~1 --hard", "git -C x reset --hard"}, []string{"git reset", "git reset --soft HEAD~1"}},
		{"git clean", []string{"git clean -fd", "git -C x clean -fdx"}, []string{"git clean -n", "git clean -fdn", "git clean --dry-run"}},
		{"docker compose down -v", []string{
			"docker compose down -v", "docker-compose down --volumes", "docker compose -p x -f a.yml down --rmi local -v", "docker --context c compose down -v",
		}, []string{"docker compose down", "docker compose -f v.yml down", "docker compose up -d"}},
		{"php artisan migrate:fresh", []string{
			"php artisan migrate:fresh --seed", "./vendor/bin/sail artisan migrate:fresh", "docker compose exec -T app php artisan migrate:fresh",
			"docker exec -it -u www app php8.3 artisan migrate:fresh", "./artisan migrate:fresh", `docker exec app sh -c "php artisan migrate:fresh"`,
		}, []string{"php artisan migrate", "php artisan migrate:fresh --env=testing", "php artisan migrate:fresh --env testing", "grep migrate:fresh x"}},
		{"ssh", []string{"ssh me@host ls", "FOO=1 ssh host"}, []string{"ssh-keygen -t ed25519", "cat ~/.ssh/config"}},
		{"rsync", []string{"rsync -a dist/ me@host:/srv", "rsync -a host:/x ."}, []string{"rsync -a dist/ out/", "rsync --exclude=a:b x y", `rsync -a C:\a b`}},
		{"sudo", []string{"sudo ls", "echo x | sudo tee y"}, []string{"docker exec app sudo ls"}},
		{"docker", []string{"docker ps", "docker compose up"}, []string{"dockerx"}},
	} {
		for _, cmd := range c.yes {
			if !matches(cmd, c.rule, false) {
				t.Errorf("%q does not cover %q", c.rule, cmd)
			}
		}
		for _, cmd := range c.not {
			if matches(cmd, c.rule, false) {
				t.Errorf("%q covers %q", c.rule, cmd)
			}
		}
	}
}

// a Block rule has no exceptions
func TestStrict(t *testing.T) {
	for cmd, rule := range map[string]string{"rm -rf node_modules": "rm -rf", "rsync a b": "rsync", "git clean -n": "git clean"} {
		if !matches(cmd, rule, true) || matches(cmd, rule, false) {
			t.Errorf("%q / %q", cmd, rule)
		}
	}
}
