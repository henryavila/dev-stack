package domain

// Requirement é o pedido de um recurso por uma fonte.
type Requirement struct {
	Resource Resource
	By       string // project.id de quem pede
	Key      string // chave do TOML, para a mensagem: "services.redis"
}

// Chaves de Spec com regra própria no resolve e no plan.
const (
	SpecMin   = "min"   // piso da faixa, inclusive
	SpecBelow = "below" // teto da faixa, exclusive
	SpecRun   = "run"   // "started": o serviço tem de estar de pé
)
