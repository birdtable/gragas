package coreapi

import "testing"

// TestACommandThatMayHoldALoginIsNotShown: a row quotes a command of the
// project's only where nothing in it reads as a login. Risk: a login written
// in a common way is printed, or a usual command is hidden for nothing.
func TestACommandThatMayHoldALoginIsNotShown(t *testing.T) {
	t.Parallel()
	for name, text := range map[string]string{
		"a user after joined options":       `fetch -fsSu bob:zq1x host.example`,
		"a user joined to its option":       `fetch -ubob:zq1x host.example`,
		"a proxy's user":                    `fetch --proxy-user bob:zq1x host.example`,
		"a user after an equals sign":       `fetch --user=bob:zq1x host.example`,
		"a user in a variable's braces":     `fetch -u "${CI_USER}:zq1x" host.example`,
		"a user with its domain":            `fetch -u 'CORP\bob:zq1x' host.example`,
		"a user a command gives":            `fetch -u $(whoami):zq1x host.example`,
		"a user a quoted command gives":     `fetch -u "$(id -un):zq1x" host.example`,
		"a long option and braces":          `fetch --user "${CI_USER}:zq1x" host.example`,
		"a user in a subshell":              `(fetch -u bob:zq1x host.example)`,
		"a user in escaped quotes":          `sh -c "fetch -u \"bob:zq1x\" host.example"`,
		"a user on the next line":           "fetch -u \\\nbob:zq1x host.example",
		"a user in a list of words":         `spawn("fetch",["-u","bob:zq1x"])`,
		"a user in a list in an option":     `tool --args '["-u","bob:zq1x"]'`,
		"a header of a key":                 `curl -H 'X-Api-Key: zq1x' host.example`,
		"a header of a token":               `curl -H 'PRIVATE-TOKEN: zq1x' host.example`,
		"a header with no space":            `curl -H X-Auth-Token:zq1x host.example`,
		"a header that ends in key":         `curl --header 'X-Key:zq1x' host.example`,
		"a proxy's header":                  `curl -H 'Proxy-Authorization: Basic zq1x' host.example`,
		"a cookie":                          `curl -H 'Cookie: sid=zq1x' host.example`,
		"a JSON body":                       `curl -d '{"password":"zq1x"}' host.example`,
		"a JSON body with a short name":     `curl -d '{"user":"bob","pass": "zq1x"}' host.example`,
		"a form's second field":             `curl -d 'user=bob&password=zq1x' host.example`,
		"a setting of npm's":                `npm config set //registry.example/:_authToken zq1x`,
		"a setting of npm's for every host": `npm config set _authToken zq1x`,
		"a setting of yarn's":               `yarn config set npmAuthToken zq1x`,
		"docker's login":                    `docker login -u bob -p zq1x host.example`,
		"a login in a subshell":             `echo $(docker login -p zq1x)`,
		"sshpass":                           `sshpass -p zq1x ssh host.example`,
		"sshpass after a pipe":              `true|sshpass -p zq1x ssh host.example`,
		"a passphrase":                      `gpg --passphrase zq1x --sign x`,
		"an option that ends in pass":       `tool --pass zq1x`,
		"a variable that ends in pass":      `DB_PASS=zq1x npm test`,
		"sshpass's variable":                `SSHPASS=zq1x npm test`,
		"a variable that ends in pwd":       `MYSQL_PWD=zq1x npm test`,
		"a variable that ends in key":       `SIGNING_KEY=zq1x npm test`,
		"a variable that ends in pat":       `GH_PAT=zq1x npm test`,
		"a private key":                     `tool --private-key zq1x`,
		"an option's own setting":           `dotnet push -p:ApiKey=zq1x`,
		"a key that ends in equals signs":   `SIGNING_KEY=zq1x== npm test`,
		"an option's key that ends in them": `tool --private-key=zq1x==`,
		"a pass with an equals sign in it":  `DB_PASS=a=zq1x npm test`,
		"a name behind an equals sign":      `tool -p:X=y --define=DB_PASS=zq1x`,
		"an option key that ends in one":    `tool --key=zq1x=`,
		"a header joined to its option":     `wget --header=X-Api-Key:zq1x host.example`,
		"a header joined to it, quoted":     `wget "--header=PRIVATE-TOKEN: zq1x" host.example`,
		"a header in a setting of git's":    `git -c "http.extraheader=AUTHORIZATION: basic zq1x" fetch`,
		"a login by its name":               `sonar-scanner -Dsonar.login=zq1x`,
		"a key parted by a dot":             `tool -Dsigning.key=zq1x`,
		"a JSON body in double quotes":      `curl -d "{\"pass\":\"zq1x\"}" host.example`,
		"a key in one":                      `curl -d "{\"key\": \"zq1x\"}" host.example`,
	} {
		if got := commandShown(nil, text); got != "" {
			t.Errorf("%s: %s is shown, want it told by its place", name, text)
		}
	}
	for _, text := range []string{
		"npm run test:auth", "npm run test:auth && npm run lint", "mkdir -p dist", "go test -p 4 ./...", "make -p4", "npx jest --passWithNoTests", "npx vitest run --passWithNoTests", "npx tsc -p .", "yarn test:auth", "npx secretlint .",
		"npm run lint -- --fix", "npx tsc -p tsconfig.json", "npm run keys", "set -euo pipefail",
		"NODE_OPTIONS=--max-old-space-size=4096 npm test", "npm test -- --reporter=test:spec", "tool --script=test:auth",
	} {
		if got := commandShown(nil, text); got != text {
			t.Errorf("%s: shown as %q, want it as it is", text, got)
		}
	}
}
