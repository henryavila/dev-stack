package domain

// Origin diz como o devstack passou a cuidar de um recurso (ADR 0008).
type Origin string

const (
	OriginCreated Origin = "created"
	OriginAdopted Origin = "adopted"
)

// Valid é verdadeiro só para OriginCreated e OriginAdopted.
func (o Origin) Valid() bool {
	return o == OriginCreated || o == OriginAdopted
}
