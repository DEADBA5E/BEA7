package sysmem

func Available() uint64 { return linuxAvailable("/") }
