package config

import (
	"reflect"
	"testing"
)

// TestExceptProblems: no M2 nenhuma seção escreve no .env; a regra é
// conferida direto na função.
func TestExceptProblems(t *testing.T) {
	written := map[string]string{"REDIS_PORT": "services", "APP_PORT": "workers"}
	at := place{12, []string{"vault", "items", "env", "except"}}
	problem := func(section, key string) Problem {
		return Problem{File: mainFile, Key: "vault.items.env.except", Line: 12,
			Message: "a seção " + section + " também escreve a chave " + key + "; ponha-a em except"}
	}
	for _, c := range []struct {
		name    string
		written map[string]string
		item    vaultItem
		want    []Problem
	}{
		{"nenhuma no except", written, vaultItem{kind: kindEnv, path: ".env", exceptAt: at}, []Problem{
			problem("workers", "APP_PORT"), problem("services", "REDIS_PORT"),
		}},
		{"falta uma", written, vaultItem{kind: kindEnv, path: ".env", except: []string{"X", "APP_PORT"}, exceptAt: at}, []Problem{
			problem("services", "REDIS_PORT"),
		}},
		{"todas no except", written, vaultItem{kind: kindEnv, path: ".env", except: []string{"REDIS_PORT", "APP_PORT"}, exceptAt: at}, nil},
		{"outro tipo", written, vaultItem{kind: kindJSON, path: ".env", exceptAt: at}, nil},
		{"outro arquivo", written, vaultItem{kind: kindEnv, path: ".env.testing", exceptAt: at}, nil},
		{"ninguém escreve", nil, vaultItem{kind: kindEnv, path: ".env", exceptAt: at}, nil},
	} {
		if got := exceptProblems(c.written, []vaultItem{c.item}); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: problemas = %+v, quero %+v", c.name, got, c.want)
		}
	}
}

// TestVaultExceptPlace: o lugar é o da lista ou, sem ela, o do item.
func TestVaultExceptPlace(t *testing.T) {
	const item = "[vault.items.i]\nkind = 'env-file'\npath = '.env'\n"
	for rest, want := range map[string]int{"": 6, "\nexcept = []\n": 10} {
		data := []byte(aVault + item + rest)
		c := &checker{idx: newIndex(data)}
		doc, _ := c.decode(data)
		c.base = doc.sections
		it, ok := c.vaultItem("i", doc.Vault.Items["i"])
		if !ok || it.exceptAt.line != want {
			t.Errorf("%q: lugar = %+v, problemas = %+v; quero a linha %d", rest, it.exceptAt, c.problems, want)
		}
	}
}
