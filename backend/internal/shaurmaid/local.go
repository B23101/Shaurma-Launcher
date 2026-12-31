// local.go — збої на самому ПК: інтерфейс показує, якої частини лаунчера вони стосуються.
package shaurmaid

// Частини лаунчера, в яких стається локальний збій.
const (
	PartStorageWrite   = "storage_write"
	PartStorageCorrupt = "storage_corrupt"
	PartHWID           = "hwid"
	PartKey            = "key"
)

// LocalError — збій у лаунчері, а не на сервері чи в мережі.
type LocalError struct {
	Part string
	Err  error
}

func (e *LocalError) Error() string { return "shaurmaid: " + e.Part + ": " + e.Err.Error() }

func (e *LocalError) Unwrap() error { return e.Err }
