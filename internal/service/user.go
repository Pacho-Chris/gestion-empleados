package service

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/Pacho-Chris/gestion-empleados/internal/auth"
	"github.com/Pacho-Chris/gestion-empleados/internal/model"
	"github.com/Pacho-Chris/gestion-empleados/internal/storage"
	"github.com/Pacho-Chris/gestion-empleados/internal/store"
)

var usernamePattern = regexp.MustCompile(`^[a-z0-9._-]{3,32}$`)

type UserInput struct {
	Username         string
	FullName         string
	CedulaNumber     string
	PassportNumber   string
	Email            string
	Phone            string
	BirthDate        string
	Address          string
	Gender           string
	Nationality      string
	EducationLevel   string
	Profession       string
	MaritalStatus    string
	MarriageDate     string
	HomePhone        string
	PersonalEmail    string
	EmergencyName    string
	EmergencyPhone   string
	ConadisCard      string
	EmploymentStatus string
	FunctionalArea   string
	Position         string
	ManagerName      string
	ManagerPhone     string
	HireDate         string
	WorkPhone        string
	City             string
	OfficeAddress    string
	Notes            string
	Password         string
}

var validRelationships = map[string]bool{
	model.RelationshipChild:  true,
	model.RelationshipSpouse: true,
	model.RelationshipParent: true,
	model.RelationshipOther:  true,
}

type UserService struct {
	store   *store.Store
	storage *storage.Storage
}

func NewUserService(st *store.Store, stg *storage.Storage) *UserService {
	return &UserService{store: st, storage: stg}
}

func (s *UserService) List() ([]model.User, error) {
	return s.store.ListUsers()
}

func (s *UserService) Get(id int64) (model.User, error) {
	return s.store.GetUser(id)
}

func (s *UserService) Create(in UserInput) (model.CreatedUser, error) {
	in.Username = normalizeUsername(in.Username)
	if err := validateUsername(in.Username); err != nil {
		return model.CreatedUser{}, err
	}
	if strings.TrimSpace(in.FullName) == "" {
		return model.CreatedUser{}, fmt.Errorf("escribe al menos un nombre")
	}
	cedula, passport := strings.TrimSpace(in.CedulaNumber), strings.TrimSpace(in.PassportNumber)
	if cedula == "" {
		return model.CreatedUser{}, fmt.Errorf("el número de cédula es obligatorio")
	}
	if passport == "" {
		return model.CreatedUser{}, fmt.Errorf("el número de pasaporte es obligatorio")
	}
	exists, err := s.store.UsernameExists(in.Username, 0)
	if err != nil {
		return model.CreatedUser{}, err
	}
	if exists {
		return model.CreatedUser{}, fmt.Errorf("el usuario %q ya existe", in.Username)
	}
	cedulaExists, err := s.store.CedulaExists(cedula, 0)
	if err != nil {
		return model.CreatedUser{}, err
	}
	if cedulaExists {
		return model.CreatedUser{}, fmt.Errorf("ya existe un empleado con la cédula %q", cedula)
	}
	passportExists, err := s.store.PassportExists(passport, 0)
	if err != nil {
		return model.CreatedUser{}, err
	}
	if passportExists {
		return model.CreatedUser{}, fmt.Errorf("ya existe un empleado con el pasaporte %q", passport)
	}

	password := in.Password
	if password == "" {
		password, err = auth.GeneratePassword()
		if err != nil {
			return model.CreatedUser{}, err
		}
	}
	if len(password) < auth.MinPasswordLength {
		return model.CreatedUser{}, fmt.Errorf("la contraseña debe tener al menos %d caracteres", auth.MinPasswordLength)
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return model.CreatedUser{}, err
	}
	user, err := s.store.CreateUser(newUserFromInput(in, hash, password))
	if err != nil {
		return model.CreatedUser{}, err
	}
	_ = s.store.AddAudit("admin", "user.create", "user", user.Username)
	return model.CreatedUser{User: user, Password: password}, nil
}

func (s *UserService) Update(id int64, in UserInput) (model.User, error) {
	username := normalizeUsername(in.Username)
	if err := validateUsername(username); err != nil {
		return model.User{}, err
	}
	if strings.TrimSpace(in.FullName) == "" {
		return model.User{}, fmt.Errorf("escribe al menos un nombre")
	}
	cedula, passport := strings.TrimSpace(in.CedulaNumber), strings.TrimSpace(in.PassportNumber)
	if cedula == "" {
		return model.User{}, fmt.Errorf("el número de cédula es obligatorio")
	}
	if passport == "" {
		return model.User{}, fmt.Errorf("el número de pasaporte es obligatorio")
	}
	exists, err := s.store.UsernameExists(username, id)
	if err != nil {
		return model.User{}, err
	}
	if exists {
		return model.User{}, fmt.Errorf("el usuario %q ya existe", username)
	}
	cedulaExists, err := s.store.CedulaExists(cedula, id)
	if err != nil {
		return model.User{}, err
	}
	if cedulaExists {
		return model.User{}, fmt.Errorf("ya existe un empleado con la cédula %q", cedula)
	}
	passportExists, err := s.store.PassportExists(passport, id)
	if err != nil {
		return model.User{}, err
	}
	if passportExists {
		return model.User{}, fmt.Errorf("ya existe un empleado con el pasaporte %q", passport)
	}
	current, err := s.store.GetUser(id)
	if err != nil {
		return model.User{}, err
	}
	current.Username = username
	current.FullName = strings.TrimSpace(in.FullName)
	current.CedulaNumber = cedula
	current.PassportNumber = passport
	current.Email = strings.TrimSpace(in.Email)
	current.Phone = strings.TrimSpace(in.Phone)
	current.BirthDate = strings.TrimSpace(in.BirthDate)
	current.Address = strings.TrimSpace(in.Address)
	current.Gender = strings.TrimSpace(in.Gender)
	current.Nationality = strings.TrimSpace(in.Nationality)
	current.EducationLevel = strings.TrimSpace(in.EducationLevel)
	current.Profession = strings.TrimSpace(in.Profession)
	current.MaritalStatus = strings.TrimSpace(in.MaritalStatus)
	current.MarriageDate = strings.TrimSpace(in.MarriageDate)
	current.HomePhone = strings.TrimSpace(in.HomePhone)
	current.PersonalEmail = strings.TrimSpace(in.PersonalEmail)
	current.EmergencyName = strings.TrimSpace(in.EmergencyName)
	current.EmergencyPhone = strings.TrimSpace(in.EmergencyPhone)
	current.ConadisCard = strings.TrimSpace(in.ConadisCard)
	current.EmploymentStatus = strings.TrimSpace(in.EmploymentStatus)
	current.FunctionalArea = strings.TrimSpace(in.FunctionalArea)
	current.Position = strings.TrimSpace(in.Position)
	current.ManagerName = strings.TrimSpace(in.ManagerName)
	current.ManagerPhone = strings.TrimSpace(in.ManagerPhone)
	current.HireDate = strings.TrimSpace(in.HireDate)
	current.WorkPhone = strings.TrimSpace(in.WorkPhone)
	current.City = strings.TrimSpace(in.City)
	current.OfficeAddress = strings.TrimSpace(in.OfficeAddress)
	current.Notes = strings.TrimSpace(in.Notes)
	if err := s.store.UpdateUser(current); err != nil {
		return model.User{}, err
	}
	_ = s.store.AddAudit("admin", "user.update", "user", current.Username)
	return s.store.GetUser(id)
}

func (s *UserService) ResetPassword(id int64) (model.ResetPasswordResult, error) {
	user, err := s.store.GetUser(id)
	if err != nil {
		return model.ResetPasswordResult{}, err
	}
	password, err := auth.GeneratePassword()
	if err != nil {
		return model.ResetPasswordResult{}, err
	}
	hash, err := auth.HashPassword(password)
	if err != nil {
		return model.ResetPasswordResult{}, err
	}
	if err := s.store.UpdatePassword(id, hash, password); err != nil {
		return model.ResetPasswordResult{}, err
	}
	_ = s.store.DeleteSessionsForUser(id)
	_ = s.store.AddAudit("admin", "user.password_reset", "user", user.Username)
	return model.ResetPasswordResult{Password: password}, nil
}

// RevealPassword returns the stored portal credentials. The admin can view
// them at any time, so there is no need to reset the password.
func (s *UserService) RevealPassword(id int64) (model.PortalCredentials, error) {
	user, err := s.store.GetUser(id)
	if err != nil {
		return model.PortalCredentials{}, err
	}
	password, err := s.store.GetPasswordPlain(id)
	if err != nil {
		return model.PortalCredentials{}, err
	}
	_ = s.store.AddAudit("admin", "user.credentials_view", "user", user.Username)
	return model.PortalCredentials{Username: user.Username, Password: password}, nil
}

func (s *UserService) SetStatus(id int64, status string) error {
	if status != model.StatusActive && status != model.StatusDisabled {
		return fmt.Errorf("estado no válido")
	}
	user, err := s.store.GetUser(id)
	if err != nil {
		return err
	}
	if err := s.store.SetUserStatus(id, status); err != nil {
		return err
	}
	if status == model.StatusDisabled {
		_ = s.store.DeleteSessionsForUser(id)
	}
	_ = s.store.AddAudit("admin", "user.status", "user", user.Username+" → "+status)
	return nil
}

func (s *UserService) Delete(id int64) error {
	user, err := s.store.GetUser(id)
	if err != nil {
		return err
	}
	if err := s.store.DeleteUser(id); err != nil {
		return err
	}
	_ = s.storage.DeleteUserDir(id)
	_ = s.store.AddAudit("admin", "user.delete", "user", user.Username)
	return nil
}

func (s *UserService) GeneratePassword() (string, error) {
	return auth.GeneratePassword()
}

func newUserFromInput(in UserInput, hash, password string) store.NewUser {
	return store.NewUser{
		Username:         in.Username,
		FullName:         strings.TrimSpace(in.FullName),
		CedulaNumber:     strings.TrimSpace(in.CedulaNumber),
		PassportNumber:   strings.TrimSpace(in.PassportNumber),
		Email:            strings.TrimSpace(in.Email),
		Phone:            strings.TrimSpace(in.Phone),
		BirthDate:        strings.TrimSpace(in.BirthDate),
		Address:          strings.TrimSpace(in.Address),
		Gender:           strings.TrimSpace(in.Gender),
		Nationality:      strings.TrimSpace(in.Nationality),
		EducationLevel:   strings.TrimSpace(in.EducationLevel),
		Profession:       strings.TrimSpace(in.Profession),
		MaritalStatus:    strings.TrimSpace(in.MaritalStatus),
		MarriageDate:     strings.TrimSpace(in.MarriageDate),
		HomePhone:        strings.TrimSpace(in.HomePhone),
		PersonalEmail:    strings.TrimSpace(in.PersonalEmail),
		EmergencyName:    strings.TrimSpace(in.EmergencyName),
		EmergencyPhone:   strings.TrimSpace(in.EmergencyPhone),
		ConadisCard:      strings.TrimSpace(in.ConadisCard),
		EmploymentStatus: strings.TrimSpace(in.EmploymentStatus),
		FunctionalArea:   strings.TrimSpace(in.FunctionalArea),
		Position:         strings.TrimSpace(in.Position),
		ManagerName:      strings.TrimSpace(in.ManagerName),
		ManagerPhone:     strings.TrimSpace(in.ManagerPhone),
		HireDate:         strings.TrimSpace(in.HireDate),
		WorkPhone:        strings.TrimSpace(in.WorkPhone),
		City:             strings.TrimSpace(in.City),
		OfficeAddress:    strings.TrimSpace(in.OfficeAddress),
		Notes:            strings.TrimSpace(in.Notes),
		PasswordHash:     hash,
		PasswordPlain:    password,
	}
}

func normalizeUsername(v string) string {
	return strings.ToLower(strings.TrimSpace(v))
}

func validateUsername(v string) error {
	if !usernamePattern.MatchString(v) {
		return fmt.Errorf("el usuario debe tener 3-32 caracteres: letras minúsculas, números, punto, guion o guion bajo")
	}
	return nil
}

func ageFromISODate(iso string) int {
	birth, err := time.Parse("2006-01-02", iso)
	if err != nil {
		return 0
	}
	now := time.Now()
	age := now.Year() - birth.Year()
	if now.YearDay() < birth.YearDay() {
		age--
	}
	if age < 0 {
		return 0
	}
	return age
}

// portalStatus disables portal access for imported employees whose ESTATUS is
// not ACTIVO, while preserving the original text on the ficha.
func portalStatus(employmentStatus string) string {
	value := strings.ToUpper(strings.TrimSpace(employmentStatus))
	value = strings.Map(foldRune, value)
	if value == "" || value == "ACTIVO" {
		return model.StatusActive
	}
	return model.StatusDisabled
}
