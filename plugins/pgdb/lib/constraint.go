package lib

// Constraint is a named rule attached to a ModelField.
type Constraint interface {
	Name() string
}

// Cardinality describes the shape of a relationship constraint.
type Cardinality int

const (
	// CardinalityOneToOne denotes a one-to-one foreign-key relation.
	CardinalityOneToOne Cardinality = iota
	// CardinalityOneToMany denotes a one-to-many relation whose FK lives on the remote model.
	CardinalityOneToMany
	// CardinalityManyToOne denotes a many-to-one relation whose FK lives on the local model.
	CardinalityManyToOne
	// CardinalityManyToMany denotes a many-to-many relation joined through an intermediary model.
	CardinalityManyToMany
)

// Link is one INNER JOIN step. Right belongs to Model.
type Link struct {
	Left  ModelField
	Model *Model
	Right ModelField
}

// Relation is a Constraint that can produce join links from a local field.
type Relation interface {
	Constraint
	Cardinality() Cardinality
	// Links returns the join steps needed when joining from local.
	Links(local ModelField) []Link
}

// ManyToOne treats the local field as a foreign key to Remote.RemoteField.
type ManyToOne struct {
	ConstraintName string
	Remote         *Model
	RemoteField    ModelField
}

// Name returns the constraint name, used as the SQL join alias and Lucene path prefix.
func (r ManyToOne) Name() string { return r.ConstraintName }

// Cardinality returns CardinalityManyToOne.
func (r ManyToOne) Cardinality() Cardinality { return CardinalityManyToOne }

// Links returns the single INNER JOIN step from local to Remote.RemoteField.
func (r ManyToOne) Links(local ModelField) []Link {
	return []Link{{Left: local, Model: r.Remote, Right: r.RemoteField}}
}

// OneToOne treats the local field as a foreign key to Remote.RemoteField.
type OneToOne struct {
	ConstraintName string
	Remote         *Model
	RemoteField    ModelField
}

// Name returns the constraint name, used as the SQL join alias and Lucene path prefix.
func (r OneToOne) Name() string { return r.ConstraintName }

// Cardinality returns CardinalityOneToOne.
func (r OneToOne) Cardinality() Cardinality { return CardinalityOneToOne }

// Links returns the single INNER JOIN step from local to Remote.RemoteField.
func (r OneToOne) Links(local ModelField) []Link {
	return []Link{{Left: local, Model: r.Remote, Right: r.RemoteField}}
}

// OneToMany places the foreign key on the remote model: Remote.RemoteField
// references the local field.
type OneToMany struct {
	ConstraintName string
	Remote         *Model
	RemoteField    ModelField
}

// Name returns the constraint name, used as the SQL join alias and Lucene path prefix.
func (r OneToMany) Name() string { return r.ConstraintName }

// Cardinality returns CardinalityOneToMany.
func (r OneToMany) Cardinality() Cardinality { return CardinalityOneToMany }

// Links returns the single INNER JOIN step from local to Remote.RemoteField.
func (r OneToMany) Links(local ModelField) []Link {
	return []Link{{Left: local, Model: r.Remote, Right: r.RemoteField}}
}

// ManyToMany joins through Through: ThroughLocal matches local,
// ThroughRemote matches Remote.RemoteField.
type ManyToMany struct {
	ConstraintName string
	Through        *Model
	ThroughLocal   ModelField
	ThroughRemote  ModelField
	Remote         *Model
	RemoteField    ModelField
}

// Name returns the constraint name, used as the SQL join alias and Lucene path prefix.
func (r ManyToMany) Name() string { return r.ConstraintName }

// Cardinality returns CardinalityManyToMany.
func (r ManyToMany) Cardinality() Cardinality { return CardinalityManyToMany }

// Links returns the two INNER JOIN steps: local -> Through, then Through -> Remote.
func (r ManyToMany) Links(local ModelField) []Link {
	return []Link{
		{Left: local, Model: r.Through, Right: r.ThroughLocal},
		{Left: r.ThroughRemote, Model: r.Remote, Right: r.RemoteField},
	}
}
