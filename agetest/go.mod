module github.com/lnd3/seedmix/agetest

go 1.26.0

require (
	filippo.io/age v1.3.2
	github.com/lnd3/seedmix v0.0.0
)

require (
	filippo.io/hpke v0.4.0 // indirect
	golang.org/x/crypto v0.55.0 // indirect
	golang.org/x/sys v0.50.0 // indirect
)

replace github.com/lnd3/seedmix => ../
