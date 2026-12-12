/*
===========================================================================

capstage.go - the population a progressive cap stage leaves (port-only)

Port-only, not native. The original game places every monster its nest
data names. With a cap stage in force (world/capstage,
SRO_PROGRESSIVE_CAP), the nests of monsters above the stage's cap leave the
template before the registry is built, so the regions stay open and
simply hold nothing: no monster, no unique, and with them none of their
drops. Without a stage the template is returned untouched.

===========================================================================
*/
package monster

/*
================
Template.WithoutNestsAbove

The template without the nests whose monster admit refuses by level, and
how many nests left. A monster's level is its reference's, whatever grade a
spawn rolls, so a champion or giant goes or stays with its kind. Fortress
structures and the training dummy are not population and always stay. The
references themselves stay: a quest or a GM may still name one.
================
*/
func (t Template) WithoutNestsAbove(admit func(level uint8) bool) (Template, int) {
	kept := make([]NestRow, 0, len(t.Nests))
	for _, nest := range t.Nests {
		ref, known := t.Refs[nest.RefObjID]
		if known && !ref.Structure && !ref.TrainingDummy && !admit(ref.Level) {
			continue
		}
		kept = append(kept, nest)
	}
	removed := len(t.Nests) - len(kept)
	if removed == 0 {
		return t, 0
	}
	result := TemplateFromParts(t.Refs, kept)
	result.EvidenceMatches = t.EvidenceMatches
	result.SummonRefs = append([]uint32(nil), t.SummonRefs...)
	return result, removed
}
