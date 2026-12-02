package pagination

// Nilai default & batas jumlah item per halaman.
const (
	DefaultPerPage = 10
	MaxPerPage     = 100
)

// Params menampung parameter pagination yang sudah divalidasi.
type Params struct {
	Page    int
	PerPage int
}

// New menormalkan page & per_page (min 1, per_page maksimal MaxPerPage),
// meniru perPage() pada Api\LeaveRequestController Laravel.
func New(page, perPage int) Params {
	if page < 1 {
		page = 1
	}
	if perPage < 1 {
		perPage = DefaultPerPage
	}
	if perPage > MaxPerPage {
		perPage = MaxPerPage
	}
	return Params{Page: page, PerPage: perPage}
}

// Offset mengembalikan offset SQL.
func (p Params) Offset() int {
	return (p.Page - 1) * p.PerPage
}

// Limit mengembalikan limit SQL.
func (p Params) Limit() int {
	return p.PerPage
}
