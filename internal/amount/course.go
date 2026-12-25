package amount

// Course is an exchange rate the way banks print it: how much of another currency one euro is, in
// hundred-thousandths. 1.0704 is 107040.
type Course int64

const courseUnit = 100_000

// CourseOf is the rate at which a sum in another currency became these euros.
func CourseOf(other, euros Cents) Course {
	if other <= 0 || euros <= 0 {
		return 0
	}
	return Course(MulDiv(int64(other), courseUnit, int64(euros)))
}

// Euros is what a sum in the other currency is in euros; nothing without a rate.
func (r Course) Euros(other Cents) Cents {
	if r <= 0 {
		return 0
	}
	return Cents(MulDiv(int64(other), courseUnit, int64(r)))
}

// Turned is the rate seen from the other side: 0.9342 euros for a dollar are 1.0704 dollars for a euro.
func (r Course) Turned() Course {
	if r <= 0 {
		return 0
	}
	return Course(MulDiv(courseUnit, courseUnit, int64(r)))
}

// Decimal writes the rate without needless zeros: 1.0704.
func (r Course) Decimal() string { return point(int64(r), 5, 0, ".") }

// MarshalJSON writes 1.0704.
func (r Course) MarshalJSON() ([]byte, error) { return []byte(r.Decimal()), nil }

// UnmarshalJSON reads it.
func (r *Course) UnmarshalJSON(b []byte) error {
	v, err := number(b, 5)
	*r = Course(v)
	return err
}
