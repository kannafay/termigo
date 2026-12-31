package host

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestSSHConfigParseAndImport(t *testing.T) {
	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")
	confD := filepath.Join(sshDir, "conf.d")
	if err := os.MkdirAll(confD, 0700); err != nil {
		t.Fatal(err)
	}
	keyPath := filepath.Join(sshDir, "id_prod")
	if err := os.WriteFile(keyPath, []byte("dummy-key"), 0600); err != nil {
		t.Fatal(err)
	}

	mainConfig := `
# Global includes and defaults
Include conf.d/*.conf

Host bastion-1
    HostName 203.0.113.10
    User ops
    Port 2222
    ForwardAgent yes
    IdentityFile "~/.ssh/id_prod"

Host bastion-2
    HostName 10.0.0.5
    User gw

Host prod-web
    HostName %h.corp.test
    ProxyJump bastion-1,bastion-2
    LocalForward 127.0.0.1:8080 127.0.0.1:80
    RemoteForward 9000 localhost:3000
    DynamicForward 1080

Match host prod-web
    User should-be-ignored

Host prod-* !prod-skip
    User deploy

Host *
    User fallback-user
    Port 2200
`
	subConfig := `
Host prod-skip
    HostName 10.0.2.99
`
	cfgPath := filepath.Join(sshDir, "config")
	if err := os.WriteFile(cfgPath, []byte(mainConfig), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(confD, "extra.conf"), []byte(subConfig), 0600); err != nil {
		t.Fatal(err)
	}

	book := New(t.TempDir())
	// Pre-save bastion-1 to verify duplicate detection and ProxyJump linking to an existing host.
	saved, err := book.Save(Host{
		Name:         "bastion-1",
		Address:      "203.0.113.10",
		Port:         2222,
		User:         "ops",
		Auth:         AuthKey,
		IdentityFile: keyPath,
		AgentForward: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	existingBastion := saved[0]

	preview, err := book.previewSSHConfigFrom(cfgPath, home, "localuser")
	if err != nil {
		t.Fatal(err)
	}
	if preview.Token == "" || len(preview.Entries) != 4 {
		t.Fatalf("unexpected preview: %+v", preview)
	}
	byAlias := map[string]SSHConfigEntry{}
	for _, e := range preview.Entries {
		byAlias[e.Alias] = e
	}

	b1 := byAlias["bastion-1"]
	if !b1.Duplicate || !b1.Host.AgentForward || b1.Host.IdentityFile != keyPath || b1.Host.Port != 2222 {
		t.Fatalf("bad bastion-1 preview: %+v", b1)
	}
	web := byAlias["prod-web"]
	if web.Host.Address != "prod-web.corp.test" || web.Host.User != "deploy" || web.Host.Port != 2200 {
		t.Fatalf("wildcard/first-match-wins failed for prod-web: %+v", web.Host)
	}
	if !slices.Equal(web.JumpAliases, []string{"bastion-1", "bastion-2"}) {
		t.Fatalf("bad ProxyJump aliases: %+v", web.JumpAliases)
	}
	if len(web.Host.Forwards) != 3 || web.Host.Forwards[2].Direction != ForwardDynamic || web.Host.Forwards[2].ListenPort != 1080 {
		t.Fatalf("bad forwards: %+v", web.Host.Forwards)
	}
	skip := byAlias["prod-skip"]
	if skip.Host.User != "fallback-user" {
		t.Fatalf("negated pattern failed for prod-skip: %+v", skip.Host)
	}

	// Import bastion-1 (duplicate), bastion-2, and prod-web into group "Imported".
	result, err := book.ImportSSHConfig(preview.Token, []string{"bastion-1", "bastion-2", "prod-web"}, "Imported")
	if err != nil {
		t.Fatal(err)
	}
	if result.Added != 2 || result.Skipped != 1 || len(result.Hosts) != 3 {
		t.Fatalf("unexpected import result: %+v", result)
	}
	var importedB2, importedWeb Host
	for _, h := range result.Hosts {
		if h.Name == "bastion-2" {
			importedB2 = h
		}
		if h.Name == "prod-web" {
			importedWeb = h
		}
	}
	if importedWeb.Group != "Imported" || importedB2.Group != "Imported" {
		t.Fatalf("group not applied: b2=%q web=%q", importedB2.Group, importedWeb.Group)
	}
	if !slices.Equal(importedWeb.JumpChain(), []string{existingBastion.ID, importedB2.ID}) {
		t.Fatalf("ProxyJump did not link existing + imported hops: got %v want [%s %s]", importedWeb.JumpChain(), existingBastion.ID, importedB2.ID)
	}

	// Reusing an expired preview token must fail.
	if _, err := book.ImportSSHConfig(preview.Token, []string{"prod-skip"}, ""); err == nil {
		t.Fatal("accepted expired preview token")
	}
}

func TestSSHConfigMissingFile(t *testing.T) {
	home := t.TempDir()
	book := New(t.TempDir())
	preview, err := book.previewSSHConfigFrom(filepath.Join(home, ".ssh", "config"), home, "dev")
	if err != nil || !preview.Missing || len(preview.Entries) != 0 {
		t.Fatalf("expected missing preview, got %+v %v", preview, err)
	}
}

func TestSSHConfigConditionalIncludePreservesEnclosingScope(t *testing.T) {
	home := t.TempDir()
	sshDir := filepath.Join(home, ".ssh")
	confD := filepath.Join(sshDir, "conf.d")
	if err := os.MkdirAll(confD, 0700); err != nil {
		t.Fatal(err)
	}

	mainConfig := `
Host prod-web
    HostName 10.0.1.10

Host dev-box
    HostName 10.0.2.20

Host prod-*
    Include conf.d/prod_only.conf
`
	condConfig := `
User prod-ops
Port 2222
`
	cfgPath := filepath.Join(sshDir, "config")
	if err := os.WriteFile(cfgPath, []byte(mainConfig), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(confD, "prod_only.conf"), []byte(condConfig), 0600); err != nil {
		t.Fatal(err)
	}

	book := New(t.TempDir())
	preview, err := book.previewSSHConfigFrom(cfgPath, home, "localuser")
	if err != nil {
		t.Fatal(err)
	}
	byAlias := map[string]SSHConfigEntry{}
	for _, e := range preview.Entries {
		byAlias[e.Alias] = e
	}
	if got := byAlias["prod-web"].Host; got.User != "prod-ops" || got.Port != 2222 {
		t.Fatalf("expected conditional Include to apply to prod-web, got %+v", got)
	}
	if got := byAlias["dev-box"].Host; got.User != "localuser" || got.Port != 22 {
		t.Fatalf("conditional Include leaked into unrelated dev-box: %+v", got)
	}
}
