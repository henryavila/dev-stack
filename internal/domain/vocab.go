// Package domain guarda os tipos puros do núcleo: vocabulários, recurso,
// ação, declaração de observação, itens e eventos da saída (ADRs 0001, 0003,
// 0006 e 0023). Não importa nada do módulo nem faz IO (D05-29).
package domain

// Effect é o efeito declarado de uma Action (ADR 0003, item 1).
type Effect string

const (
	EffectRead        Effect = "read"
	EffectCreate      Effect = "create"
	EffectStart       Effect = "start"
	EffectRewrite     Effect = "rewrite"
	EffectDestructive Effect = "destructive"
)

// Effects devolve os cinco efeitos, nesta ordem, num slice novo a cada chamada.
func Effects() []Effect {
	return []Effect{EffectRead, EffectCreate, EffectStart, EffectRewrite, EffectDestructive}
}

// Valid é falso para "" (D05-38) e para todo valor fora de Effects.
func (e Effect) Valid() bool {
	for _, v := range Effects() {
		if e == v {
			return true
		}
	}
	return false
}

// ResourceKind é o tipo de recurso (ADR 0001; D05-35).
type ResourceKind string

const (
	KindPackage   ResourceKind = "package"
	KindTool      ResourceKind = "tool"
	KindPHP       ResourceKind = "php"
	KindService   ResourceKind = "service"
	KindWorker    ResourceKind = "worker"
	KindSite      ResourceKind = "site"
	KindCA        ResourceKind = "ca"
	KindFile      ResourceKind = "file"
	KindVaultItem ResourceKind = "vault-item"
	KindStep      ResourceKind = "step"
)

// ResourceKinds devolve os dez tipos da tabela do ADR 0001, nesta ordem, num
// slice novo a cada chamada.
func ResourceKinds() []ResourceKind {
	return []ResourceKind{
		KindPackage, KindTool, KindPHP, KindService, KindWorker,
		KindSite, KindCA, KindFile, KindVaultItem, KindStep,
	}
}

// Valid é falso para "" e para todo valor fora de ResourceKinds.
func (k ResourceKind) Valid() bool {
	for _, v := range ResourceKinds() {
		if k == v {
			return true
		}
	}
	return false
}

// Removal declara se o provider remove o que cria (ADR 0010, regra 6).
type Removal string

const (
	RemovalTested Removal = "tested" // remove; o harness prova criar e remover
	RemovalNever  Removal = "never"  // declara que não remove
)

// Valid é verdadeiro só para RemovalTested e RemovalNever.
func (r Removal) Valid() bool {
	return r == RemovalTested || r == RemovalNever
}

// ItemState é o estado de um item da saída (ADR 0006; D05-49).
type ItemState string

const (
	ItemOK         ItemState = "ok"
	ItemFail       ItemState = "fail"
	ItemWarn       ItemState = "warn"
	ItemSkip       ItemState = "skip"
	ItemAction     ItemState = "action"
	ItemUnverified ItemState = "unverified"
)

// ItemStates devolve os seis estados, nesta ordem, num slice novo a cada
// chamada.
func ItemStates() []ItemState {
	return []ItemState{ItemOK, ItemFail, ItemWarn, ItemSkip, ItemAction, ItemUnverified}
}

// Valid é falso para "" e para todo valor fora de ItemStates.
func (s ItemState) Valid() bool {
	for _, v := range ItemStates() {
		if s == v {
			return true
		}
	}
	return false
}

// ExitCode é o código de saída (ADR 0006, item 1). O zero é o sucesso.
type ExitCode int

const (
	ExitOK         ExitCode = 0
	ExitFail       ExitCode = 1
	ExitIncomplete ExitCode = 2
)

// Command é o comando da CLI que produziu a saída (campo command do schema 1).
type Command string

const (
	CommandVersion     Command = "version"
	CommandValidate    Command = "validate"
	CommandProjectAdd  Command = "project add"
	CommandProjectList Command = "project list"
	CommandCheck       Command = "check"
	CommandInstall     Command = "install"

	CommandIdentityNew    Command = "identity new"
	CommandIdentityImport Command = "identity import"
	CommandIdentityShow   Command = "identity show"

	CommandVaultCapture Command = "vault capture"
	CommandVaultEdit    Command = "vault edit"
	CommandVaultApply   Command = "vault apply"
	CommandVaultStatus  Command = "vault status"
	CommandVaultList    Command = "vault list"

	CommandVaultRecipientsList    Command = "vault recipients list"
	CommandVaultRecipientsAdd     Command = "vault recipients add"
	CommandVaultRecipientsRemove  Command = "vault recipients remove"
	CommandVaultRecipientsReplace Command = "vault recipients replace"
	CommandVaultRotated           Command = "vault rotated"
)

// Valid é verdadeiro só para os comandos declarados.
func (c Command) Valid() bool {
	switch c {
	case CommandVersion, CommandValidate, CommandProjectAdd,
		CommandProjectList, CommandCheck, CommandInstall,
		CommandIdentityNew, CommandIdentityImport, CommandIdentityShow,
		CommandVaultCapture, CommandVaultEdit, CommandVaultApply, CommandVaultStatus, CommandVaultList,
		CommandVaultRecipientsList, CommandVaultRecipientsAdd, CommandVaultRecipientsRemove, CommandVaultRecipientsReplace,
		CommandVaultRotated:
		return true
	}
	return false
}

// EventKind é o tipo de um Event.
type EventKind string

const EventItem EventKind = "item"

// Valid é verdadeiro só para os tipos de evento declarados.
func (k EventKind) Valid() bool {
	return k == EventItem
}
