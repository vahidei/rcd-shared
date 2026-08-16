package record_control

import (
	"fmt"
	"log/slog"
	"reflect"
	"sync"

	recordcontrolv1 "github.com/vahidei/rcd-contracts/gen/go/api/record_control/v1"
	"google.golang.org/grpc"
	"gorm.io/gorm"
	"gorm.io/gorm/schema"
)

// Module owns the RecordControl implementation and model registry.
// It never creates or starts a gRPC server.
type Module struct {
	recordcontrolv1.UnimplementedRecordControlServiceServer

	db     *gorm.DB
	mu     sync.RWMutex
	tables map[string]*schema.Schema
}

func New(db *gorm.DB) (*Module, error) {
	if db == nil {
		return nil, fmt.Errorf("recordcontrol: db is required")
	}

	slog.Debug("record control module initialized")

	return &Module{
		db:     db,
		tables: make(map[string]*schema.Schema),
	}, nil
}

// AddModels registers GORM models. Table names, columns and primary keys are
// read from GORM metadata; no table/key configuration is required.
func (m *Module) AddModels(models ...any) error {
	if len(models) == 0 {
		return fmt.Errorf("recordcontrol: at least one model is required")
	}

	for _, model := range models {
		if model == nil {
			return fmt.Errorf("recordcontrol: model cannot be nil")
		}

		rv := reflect.ValueOf(model)
		if (rv.Kind() == reflect.Pointer || rv.Kind() == reflect.Interface) && rv.IsNil() {
			return fmt.Errorf("recordcontrol: model cannot be a nil pointer")
		}

		typ := reflect.TypeOf(model)
		if typ.Kind() == reflect.Pointer {
			typ = typ.Elem()
		}
		if typ.Kind() != reflect.Struct {
			return fmt.Errorf("recordcontrol: model %T must be a struct or pointer to struct", model)
		}

		s, err := schema.Parse(model, &sync.Map{}, m.db.NamingStrategy)
		if err != nil {
			return fmt.Errorf("recordcontrol: parse model %T: %w", model, err)
		}
		if s.Table == "" {
			return fmt.Errorf("recordcontrol: model %T has no table name", model)
		}
		if len(s.PrimaryFields) == 0 {
			return fmt.Errorf("recordcontrol: model %T has no GORM primary key", model)
		}

		m.mu.Lock()
		if _, exists := m.tables[s.Table]; exists {
			m.mu.Unlock()
			return fmt.Errorf("recordcontrol: table %q is already registered", s.Table)
		}
		m.tables[s.Table] = s
		m.mu.Unlock()

		slog.Debug("record control model registered",
			"table", s.Table,
			"model", typ.String(),
			"primary_keys", primaryKeyNames(s),
		)
	}

	return nil
}

// Register attaches RecordControlService to an already-created gRPC server.
// It does not create a new server, listener, port or goroutine.
func (m *Module) Register(registrar grpc.ServiceRegistrar) error {
	if registrar == nil {
		return fmt.Errorf("recordcontrol: gRPC service registrar is required")
	}
	m.mu.RLock()
	registeredModels := len(m.tables)
	m.mu.RUnlock()
	if registeredModels == 0 {
		return fmt.Errorf("recordcontrol: no models have been registered")
	}
	recordcontrolv1.RegisterRecordControlServiceServer(registrar, m)
	slog.Info("record control service registered", "models", registeredModels)
	return nil
}

func (m *Module) lookupTable(name string) (*schema.Schema, error) {
	m.mu.RLock()
	s := m.tables[name]
	m.mu.RUnlock()

	if s == nil {
		return nil, fmt.Errorf("recordcontrol: table %q is not registered", name)
	}
	return s, nil
}

func primaryKeyNames(s *schema.Schema) []string {
	keys := make([]string, 0, len(s.PrimaryFields))
	for _, field := range s.PrimaryFields {
		keys = append(keys, field.DBName)
	}
	return keys
}
