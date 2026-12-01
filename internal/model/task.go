// Package model описує модель повідомлення, яке циркулює між сервісами
// конвеєра: виробником (producer), брокером RabbitMQ та воркером.
package model

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// VideoTask - завдання на підготовку медіапотоку. Саме ця структура
// серіалізується в JSON і публікується в чергу video_tasks.
type VideoTask struct {
	ID         string    `json:"id"`
	Filename   string    `json:"filename"`
	Resolution string    `json:"resolution"`
	CreatedAt  time.Time `json:"created_at"`
}

// SupportedResolutions - перелік роздільних здатностей, які вміє обробляти
// конвеєр. Будь-яке інше значення вважається некоректним завданням і
// відправляється до черги відхилених повідомлень.
var SupportedResolutions = []string{"480p", "720p", "1080p", "2160p"}

// ErrEmptyID, ErrEmptyFilename і ErrUnsupportedResolution описують причини
// відхилення завдання. Воркер використовує їх для журналювання та NACK.
var (
	ErrEmptyID               = errors.New("task id is empty")
	ErrEmptyFilename         = errors.New("filename is empty")
	ErrUnsupportedResolution = errors.New("unsupported resolution")
	ErrCreatedAtNotSet       = errors.New("created_at is not set")
)

// New створює нове завдання з унікальним ідентифікатором і поточною міткою часу.
func New(filename, resolution string) VideoTask {
	return VideoTask{
		ID:         uuid.NewString(),
		Filename:   filename,
		Resolution: resolution,
		CreatedAt:  time.Now().UTC(),
	}
}

// IsSupportedResolution перевіряє, чи входить роздільна здатність до переліку
// підтримуваних конвеєром.
func IsSupportedResolution(resolution string) bool {
	for _, r := range SupportedResolutions {
		if r == resolution {
			return true
		}
	}
	return false
}

// Validate перевіряє обов'язкові поля завдання. Воркер викликає її одразу після
// десеріалізації JSON: невалідне завдання не повинно потрапляти в обробку.
func (t VideoTask) Validate() error {
	switch {
	case t.ID == "":
		return ErrEmptyID
	case t.Filename == "":
		return ErrEmptyFilename
	case t.CreatedAt.IsZero():
		return ErrCreatedAtNotSet
	case !IsSupportedResolution(t.Resolution):
		return fmt.Errorf("%w: %q", ErrUnsupportedResolution, t.Resolution)
	}
	return nil
}
