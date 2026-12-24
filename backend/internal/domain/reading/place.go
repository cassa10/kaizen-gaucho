package reading

type PlaceType string

const (
	PlaceUnfiled  PlaceType = "unfiled"
	PlaceProject  PlaceType = "project"
	PlaceArea     PlaceType = "area"
	PlaceResource PlaceType = "resource"
	PlaceArchive  PlaceType = "archive"
)

// Place es el único lugar de una nota (RN-71). En una archivada, ID y Name son su origen. Name solo se lee.
type Place struct {
	Type PlaceType
	ID   *string
	Name *string
}

// Validate revisa el pedido de cambio de lugar: el ID va con proyecto, área y recurso, y sobra en el resto.
func (p Place) Validate() error {
	switch p.Type {
	case PlaceProject, PlaceArea, PlaceResource:
		if p.ID == nil || *p.ID == "" {
			return ErrPlaceID
		}
	case PlaceUnfiled, PlaceArchive:
		if p.ID != nil {
			return ErrPlaceID
		}
	default:
		return ErrPlaceType
	}
	return nil
}
