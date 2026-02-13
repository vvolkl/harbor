// Copyright Project Harbor Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//    http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package unpack

import (
	"bytes"
	"context"
	"fmt"
)

// fileWriter implements the storagedriver.FileWriter interface
type fileWriter struct {
	driver *driver
	path   string
	buffer bytes.Buffer
	size   int64
	closed bool
	cancel context.CancelFunc
}

func newFileWriter(d *driver, path string) *fileWriter {
	return &fileWriter{
		driver: d,
		path:   path,
	}
}

// Write writes len(p) bytes from p to the underlying data stream
func (fw *fileWriter) Write(p []byte) (int, error) {
	if fw.closed {
		return 0, fmt.Errorf("writer is closed")
	}

	n, err := fw.buffer.Write(p)
	fw.size += int64(n)
	return n, err
}

// Size returns the number of bytes written to this FileWriter
func (fw *fileWriter) Size() int64 {
	return fw.size
}

// Close closes the FileWriter
func (fw *fileWriter) Close() error {
	if fw.closed {
		return fmt.Errorf("writer already closed")
	}

	fw.closed = true

	// Write the buffered content to storage
	ctx := context.Background()
	if err := fw.driver.PutContent(ctx, fw.path, fw.buffer.Bytes()); err != nil {
		return fmt.Errorf("failed to write content: %v", err)
	}

	return nil
}

// Cancel cancels the FileWriter
func (fw *fileWriter) Cancel() error {
	if fw.cancel != nil {
		fw.cancel()
	}
	fw.closed = true
	return nil
}

// Commit flushes all content written to this FileWriter
func (fw *fileWriter) Commit() error {
	if fw.closed {
		return fmt.Errorf("writer is closed")
	}

	fw.closed = true

	// Write the buffered content to storage
	ctx := context.Background()
	if err := fw.driver.PutContent(ctx, fw.path, fw.buffer.Bytes()); err != nil {
		return fmt.Errorf("failed to commit content: %v", err)
	}

	return nil
}
