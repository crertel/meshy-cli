package cli_test

import (
	"bytes"
	"encoding/json"
	"io"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crertel/meshy-cli/internal/cli"
	"github.com/crertel/meshy-cli/internal/store"
)

func TestProfileCRUD(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "p.db")
	st, err := store.Open(dbPath)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	// list includes builtins
	all, err := cli.ListAllProfiles(st)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) < 4 {
		t.Fatalf("expected builtins, got %d", len(all))
	}

	// create from game-hero
	var out bytes.Buffer
	app := &cli.App{Store: st, Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}
	if err := cli.ExecuteWithApp(app, []string{
		"--db", dbPath, "--json",
		"profile", "create", "my-game",
		"--from", "game-lowpoly",
		"--target-polycount", "15000",
		"--texture-model", "meshy-n1",
		"--description", "my custom lowpoly",
	}); err != nil {
		t.Fatal(err)
	}

	p, ok, err := cli.ResolveProfile(st, "my-game")
	if err != nil || !ok {
		t.Fatalf("resolve: %v ok=%v", err, ok)
	}
	if p.TargetPolycount != 15000 || p.Source != "user" || p.TextureModel != "meshy-n1" {
		t.Fatalf("%+v", p)
	}

	// shadow builtin
	if err := cli.ExecuteWithApp(&cli.App{Store: st, Print: &cli.Printer{Out: io.Discard, Err: io.Discard}}, []string{
		"--db", dbPath,
		"profile", "update", "game-hero",
		"--target-polycount", "42000",
	}); err != nil {
		t.Fatal(err)
	}
	p, ok, err = cli.ResolveProfile(st, "game-hero")
	if err != nil || !ok || p.TargetPolycount != 42000 || p.Source != "user" {
		t.Fatalf("shadow: %+v ok=%v err=%v", p, ok, err)
	}

	// list JSON
	out.Reset()
	if err := cli.ExecuteWithApp(&cli.App{Store: st, Print: &cli.Printer{JSON: true, Out: &out, Err: io.Discard}}, []string{
		"--db", dbPath, "--json", "profile", "list",
	}); err != nil {
		t.Fatal(err)
	}
	var listed []map[string]any
	if err := json.Unmarshal(out.Bytes(), &listed); err != nil {
		t.Fatal(err)
	}
	// game-hero user shadow: only one game-hero entry
	nHero := 0
	for _, row := range listed {
		if row["name"] == "game-hero" {
			nHero++
		}
	}
	if nHero != 1 {
		t.Fatalf("expected one game-hero, got %d in %s", nHero, out.String())
	}

	// delete user override restores builtin
	if err := cli.ExecuteWithApp(&cli.App{Store: st, Print: &cli.Printer{Out: io.Discard, Err: io.Discard}}, []string{
		"--db", dbPath, "profile", "delete", "game-hero",
	}); err != nil {
		t.Fatal(err)
	}
	p, ok, err = cli.ResolveProfile(st, "game-hero")
	if err != nil || !ok || p.Source != "builtin" || p.TargetPolycount != 50000 {
		t.Fatalf("restored builtin: %+v", p)
	}

	// topology round-trips through a user profile cloned from quad
	if err := cli.ExecuteWithApp(&cli.App{Store: st, Print: &cli.Printer{Out: io.Discard, Err: io.Discard}}, []string{
		"--db", dbPath, "profile", "create", "styled",
		"--from", "quad", "--topology", "triangle",
	}); err != nil {
		t.Fatal(err)
	}
	p, ok, err = cli.ResolveProfile(st, "styled")
	if err != nil || !ok || p.Topology != "triangle" || p.AIModel != "meshy-t3-preview" || p.TargetPolycount != 7500 {
		t.Fatalf("topology clone: %+v ok=%v err=%v", p, ok, err)
	}

	// cannot delete pure builtin
	err = cli.ExecuteWithApp(&cli.App{Store: st, Print: &cli.Printer{Out: io.Discard, Err: io.Discard}}, []string{
		"--db", dbPath, "profile", "delete", "cinema",
	})
	if err == nil || !strings.Contains(err.Error(), "built-in") {
		t.Fatalf("expected builtin delete error, got %v", err)
	}
}

func TestBuiltinMeshProfiles(t *testing.T) {
	low, ok := cli.ProfileByName("game-lowpoly")
	if !ok || low.AIModel != "meshy-7.5" || low.TargetPolycount != 30000 || low.ShouldRemesh == nil || !*low.ShouldRemesh || low.Topology != "" {
		t.Fatalf("game-lowpoly: %+v ok=%v", low, ok)
	}
	lowpoly, ok := cli.ProfileByName("super-lowpoly")
	if !ok || lowpoly.AIModel != "meshy-t2" || lowpoly.TargetPolycount != 4000 || lowpoly.ShouldRemesh != nil || lowpoly.Topology != "" || lowpoly.TextureModel != "meshy-7" || lowpoly.EnablePBR == nil || !*lowpoly.EnablePBR {
		t.Fatalf("super-lowpoly: %+v ok=%v", lowpoly, ok)
	}
	smart, ok := cli.ProfileByName("smart-topology")
	if !ok || smart.AIModel != "meshy-t2.5" || smart.TargetPolycount != 15000 || smart.ShouldRemesh != nil || smart.Topology != "" || smart.TextureModel != "meshy-7" || smart.EnablePBR == nil || !*smart.EnablePBR {
		t.Fatalf("smart-topology: %+v ok=%v", smart, ok)
	}
	quad, ok := cli.ProfileByName("quad")
	if !ok || quad.AIModel != "meshy-t3-preview" || quad.Topology != "quad" || quad.TargetPolycount != 7500 || quad.ShouldRemesh != nil || quad.TextureModel != "meshy-7" || quad.EnablePBR == nil || !*quad.EnablePBR {
		t.Fatalf("quad: %+v ok=%v", quad, ok)
	}
}
