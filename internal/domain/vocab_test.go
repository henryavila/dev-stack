package domain_test

import (
	"slices"
	"testing"

	"github.com/henryavila/dev-stack/internal/domain"
)

// checkList confere que list devolve exatamente want, na ordem do ADR 0023,
// que cada valor é válido e que duas chamadas não dividem o slice.
func checkList[T ~string](t *testing.T, list func() []T, valid func(T) bool, want []T) {
	t.Helper()
	got := list()
	if !slices.Equal(got, want) {
		t.Fatalf("lista = %q, quer %q", got, want)
	}
	for _, v := range got {
		if !valid(v) {
			t.Errorf("valor declarado %q é inválido", v)
		}
	}
	got[0] = "mudado"
	if again := list(); !slices.Equal(again, want) {
		t.Errorf("segunda chamada = %q depois de mudar a primeira; o slice é compartilhado", again)
	}
}

// checkInvalid confere que o zero e um valor desconhecido são inválidos.
func checkInvalid[T ~string](t *testing.T, valid func(T) bool, unknown T) {
	t.Helper()
	var zero T
	if valid(zero) {
		t.Errorf("o valor zero %q é válido", zero)
	}
	if valid(unknown) {
		t.Errorf("o valor desconhecido %q é válido", unknown)
	}
}

func TestEffects(t *testing.T) {
	want := []domain.Effect{"read", "create", "start", "rewrite", "destructive"}
	checkList(t, domain.Effects, domain.Effect.Valid, want)
	declared := []domain.Effect{
		domain.EffectRead, domain.EffectCreate, domain.EffectStart,
		domain.EffectRewrite, domain.EffectDestructive,
	}
	if !slices.Equal(declared, want) {
		t.Errorf("constantes = %q, quer %q", declared, want)
	}
	checkInvalid(t, domain.Effect.Valid, "delete")
}

func TestResourceKinds(t *testing.T) {
	// Os dez tipos da tabela do ADR 0001, na ordem dela.
	want := []domain.ResourceKind{
		"package", "tool", "php", "service", "worker",
		"site", "ca", "file", "vault-item", "step",
	}
	checkList(t, domain.ResourceKinds, domain.ResourceKind.Valid, want)
	declared := []domain.ResourceKind{
		domain.KindPackage, domain.KindTool, domain.KindPHP, domain.KindService,
		domain.KindWorker, domain.KindSite, domain.KindCA, domain.KindFile,
		domain.KindVaultItem, domain.KindStep,
	}
	if !slices.Equal(declared, want) {
		t.Errorf("constantes = %q, quer %q", declared, want)
	}
	checkInvalid(t, domain.ResourceKind.Valid, "vault")
}

func TestItemStates(t *testing.T) {
	want := []domain.ItemState{"ok", "fail", "warn", "skip", "action", "unverified"}
	checkList(t, domain.ItemStates, domain.ItemState.Valid, want)
	declared := []domain.ItemState{
		domain.ItemOK, domain.ItemFail, domain.ItemWarn,
		domain.ItemSkip, domain.ItemAction, domain.ItemUnverified,
	}
	if !slices.Equal(declared, want) {
		t.Errorf("constantes = %q, quer %q", declared, want)
	}
	checkInvalid(t, domain.ItemState.Valid, "OK")
}

func TestRemoval(t *testing.T) {
	for _, r := range []domain.Removal{domain.RemovalTested, domain.RemovalNever} {
		if !r.Valid() {
			t.Errorf("%q é inválido", r)
		}
	}
	if domain.RemovalTested != "tested" || domain.RemovalNever != "never" {
		t.Errorf("valores = %q e %q, quer tested e never", domain.RemovalTested, domain.RemovalNever)
	}
	checkInvalid(t, domain.Removal.Valid, "always")
}

func TestCommand(t *testing.T) {
	declared := []domain.Command{
		domain.CommandVersion, domain.CommandValidate, domain.CommandProjectAdd,
		domain.CommandProjectList, domain.CommandCheck, domain.CommandInstall,
		domain.CommandIdentityNew, domain.CommandIdentityImport, domain.CommandIdentityShow,
		domain.CommandVaultCapture, domain.CommandVaultEdit, domain.CommandVaultApply,
		domain.CommandVaultStatus, domain.CommandVaultList,
		domain.CommandVaultRecipientsList, domain.CommandVaultRecipientsAdd, domain.CommandVaultRecipientsRemove,
		domain.CommandVaultRecipientsReplace, domain.CommandVaultRotated,
	}
	want := []domain.Command{
		"version", "validate", "project add", "project list", "check", "install",
		"identity new", "identity import", "identity show",
		"vault capture", "vault edit", "vault apply", "vault status", "vault list",
		"vault recipients list", "vault recipients add", "vault recipients remove", "vault recipients replace", "vault rotated",
	}
	if !slices.Equal(declared, want) {
		t.Errorf("constantes = %q, quer %q", declared, want)
	}
	for _, c := range declared {
		if !c.Valid() {
			t.Errorf("%q é inválido", c)
		}
	}
	checkInvalid(t, domain.Command.Valid, "remove")
}

func TestEventKind(t *testing.T) {
	if domain.EventItem != "item" || !domain.EventItem.Valid() {
		t.Errorf("EventItem = %q, válido %v", domain.EventItem, domain.EventItem.Valid())
	}
	checkInvalid(t, domain.EventKind.Valid, "items")
}

func TestExitCodes(t *testing.T) {
	got := []domain.ExitCode{domain.ExitOK, domain.ExitFail, domain.ExitIncomplete}
	if want := []domain.ExitCode{0, 1, 2}; !slices.Equal(got, want) {
		t.Errorf("códigos = %v, quer %v", got, want)
	}
}
