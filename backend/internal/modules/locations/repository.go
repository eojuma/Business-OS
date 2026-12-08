package locations

import (
	"errors"

	"github.com/google/uuid"
	"gorm.io/gorm"
)

var ErrLocationNotFound = errors.New("location not found")

type Repository interface {
	Create(location *Location) error
	FindByID(id, businessID uuid.UUID) (*Location, error)
	List(businessID uuid.UUID, includeInactive bool) ([]Location, error)
	Update(location *Location) error
	Deactivate(id, businessID uuid.UUID) error
	FindDefault(businessID uuid.UUID) (*Location, error)
	Resolve(businessID uuid.UUID, requested *uuid.UUID) (uuid.UUID, error)
}

type repository struct{ db *gorm.DB }

func NewRepository(db *gorm.DB) Repository { return &repository{db: db} }

// CreateDefaultTx creates a default location for a newly created business.
func CreateDefaultTx(tx *gorm.DB, businessID uuid.UUID) error {
	var count int64
	if err := tx.Model(&Location{}).Where("business_id = ?", businessID).Count(&count).Error; err != nil {
		return err
	}
	if count > 0 {
		return nil
	}
	return tx.Create(&Location{BusinessID: businessID, Name: "Main store", IsDefault: true, Active: true}).Error
}

func (r *repository) Create(location *Location) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if location.IsDefault {
			if err := clearDefaultTx(tx, location.BusinessID); err != nil {
				return err
			}
		}
		return tx.Create(location).Error
	})
}

func (r *repository) FindByID(id, businessID uuid.UUID) (*Location, error) {
	var location Location
	if err := r.db.Where("id = ? AND business_id = ?", id, businessID).First(&location).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, ErrLocationNotFound
		}
		return nil, err
	}
	return &location, nil
}

func (r *repository) List(businessID uuid.UUID, includeInactive bool) ([]Location, error) {
	var locations []Location
	query := r.db.Where("business_id = ?", businessID)
	if !includeInactive {
		query = query.Where("active")
	}
	err := query.Order("is_default desc, name asc").Find(&locations).Error
	return locations, err
}

func (r *repository) Update(location *Location) error {
	return r.db.Transaction(func(tx *gorm.DB) error {
		if location.IsDefault {
			if err := clearDefaultTx(tx, location.BusinessID); err != nil {
				return err
			}
		}
		return tx.Save(location).Error
	})
}

func (r *repository) Deactivate(id, businessID uuid.UUID) error {
	result := r.db.Model(&Location{}).
		Where("id = ? AND business_id = ?", id, businessID).
		Updates(map[string]any{"active": false, "is_default": false})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return ErrLocationNotFound
	}
	return nil
}

func (r *repository) FindDefault(businessID uuid.UUID) (*Location, error) {
	var location Location
	err := r.db.Where("business_id = ? AND is_default AND active", businessID).First(&location).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, ErrLocationNotFound
	}
	if err != nil {
		return nil, err
	}
	return &location, nil
}

func (r *repository) Resolve(businessID uuid.UUID, requested *uuid.UUID) (uuid.UUID, error) {
	return ResolveTx(r.db, businessID, requested)
}

// ResolveTx validates an explicit location or falls back to the business
// default. It is shared by create paths that resolve the location inside their
// own transaction.
func ResolveTx(tx *gorm.DB, businessID uuid.UUID, requested *uuid.UUID) (uuid.UUID, error) {
	if requested != nil && *requested != uuid.Nil {
		var location Location
		if err := tx.Where("id = ? AND business_id = ? AND active", *requested, businessID).First(&location).Error; err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				return uuid.Nil, ErrLocationNotFound
			}
			return uuid.Nil, err
		}
		return location.ID, nil
	}
	var location Location
	if err := tx.Where("business_id = ? AND is_default AND active", businessID).First(&location).Error; err != nil {
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return uuid.Nil, err
		}
		location = Location{BusinessID: businessID, Name: "Main store", IsDefault: true, Active: true}
		if err := tx.Create(&location).Error; err != nil {
			return uuid.Nil, err
		}
	}
	return location.ID, nil
}

func clearDefaultTx(tx *gorm.DB, businessID uuid.UUID) error {
	return tx.Model(&Location{}).
		Where("business_id = ? AND is_default", businessID).
		Update("is_default", false).Error
}
