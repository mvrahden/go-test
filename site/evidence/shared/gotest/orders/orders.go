// Package orders keeps the state of an order in the database.
package orders

import "example.com/shop/shared/db"

// Orders reads and writes one customer's order.
type Orders struct{ url, customer string }

// New opens a customer's order.
func New(url, customer string) *Orders { return &Orders{url, customer} }

func (o *Orders) Place() error  { return db.Put(o.url, o.customer, "placed") }
func (o *Orders) Cancel() error { return db.Put(o.url, o.customer, "cancelled") }

// Status is the state the database holds.
func (o *Orders) Status() string {
	s, _ := db.Get(o.url, o.customer)
	return s
}
