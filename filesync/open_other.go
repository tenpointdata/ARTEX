//go:build !unix

package filesync

// nonBlock is not needed where opening a file cannot wait for a writer.
const nonBlock = 0
