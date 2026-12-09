module whitedns-soar

go 1.25.0

require github.com/getlantern/soar v0.2.6

require (
	golang.org/x/crypto v0.52.0 // indirect
	golang.org/x/sys v0.45.0 // indirect
)

replace github.com/getlantern/soar => ./third_party/soar
