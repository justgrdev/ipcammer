module ipcammer

go 1.27.4

require (
	github.com/elyor04/go-hikvision-sdk v0.0.0
	github.com/makiuchi-d/gozxing v0.1.1
	golang.org/x/image v0.48.0
	golang.org/x/sys v0.50.0
)

require (
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/xerrors v0.0.0-20200804184101-5ec99f83aff1 // indirect
)

replace github.com/elyor04/go-hikvision-sdk => ./third_party/go-hikvision-sdk
