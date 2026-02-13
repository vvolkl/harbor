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
	"archive/tar"
	"bytes"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	storagedriver "github.com/docker/distribution/registry/storage/driver"
	"github.com/docker/distribution/registry/storage/driver/base"
	"github.com/docker/distribution/registry/storage/driver/factory"
)

const driverName = "unpack"

func init() {
	factory.Register(driverName, &unpackDriverFactory{})
}

type unpackDriverFactory struct{}

func (factory *unpackDriverFactory) Create(parameters map[string]interface{}) (storagedriver.StorageDriver, error) {
	return FromParameters(parameters)
}

type driver struct {
	rootDirectory string
}

type baseEmbed struct {
	base.Base
}

// Driver is a storagedriver.StorageDriver implementation backed by unpacked directories
// When storing a blob, it unpacks the tar content to a directory
// When retrieving a blob, it tars the directory back
type Driver struct {
	baseEmbed
}

// FromParameters constructs a new Driver with a given parameters map
// Required parameters:
// - rootdirectory: The root directory where unpacked blobs will be stored
func FromParameters(parameters map[string]interface{}) (*Driver, error) {
	rootDirectory, ok := parameters["rootdirectory"]
	if !ok {
		return nil, fmt.Errorf("no rootdirectory parameter provided")
	}

	rootDir := fmt.Sprint(rootDirectory)
	if err := os.MkdirAll(rootDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create root directory: %v", err)
	}

	d := &driver{
		rootDirectory: rootDir,
	}

	return &Driver{
		baseEmbed: baseEmbed{
			Base: base.Base{
				StorageDriver: d,
			},
		},
	}, nil
}

// Name returns the human-readable "name" of the driver
func (d *driver) Name() string {
	return driverName
}

// GetContent retrieves the content stored at "path" as a []byte
// For this driver, it tars the directory at path and returns the tar content
func (d *driver) GetContent(ctx context.Context, path string) ([]byte, error) {
	fullPath := d.fullPath(path)

	// Check if directory exists
	if _, err := os.Stat(fullPath); os.IsNotExist(err) {
		return nil, storagedriver.PathNotFoundError{Path: path}
	}

	// Create tar archive from directory
	var buf bytes.Buffer
	if err := d.tarDirectory(fullPath, &buf); err != nil {
		return nil, fmt.Errorf("failed to tar directory: %v", err)
	}

	return buf.Bytes(), nil
}

// PutContent stores the []byte content at a location designated by "path"
// For this driver, it unpacks the tar content to a directory
func (d *driver) PutContent(ctx context.Context, path string, content []byte) error {
	fullPath := d.fullPath(path)

	// Create parent directories
	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return fmt.Errorf("failed to create parent directories: %v", err)
	}

	// Remove existing directory if it exists
	if err := os.RemoveAll(fullPath); err != nil {
		return fmt.Errorf("failed to remove existing directory: %v", err)
	}

	// Create directory for unpacked content
	if err := os.MkdirAll(fullPath, 0755); err != nil {
		return fmt.Errorf("failed to create directory: %v", err)
	}

	// Unpack tar content to directory using tar command
	if err := d.untarToDirectory(bytes.NewReader(content), fullPath); err != nil {
		return fmt.Errorf("failed to untar content: %v", err)
	}

	return nil
}

// Reader retrieves an io.ReadCloser for the content stored at "path"
func (d *driver) Reader(ctx context.Context, path string, offset int64) (io.ReadCloser, error) {
	content, err := d.GetContent(ctx, path)
	if err != nil {
		return nil, err
	}

	return io.NopCloser(bytes.NewReader(content[offset:])), nil
}

// Writer returns a FileWriter which will store the content written to it
func (d *driver) Writer(ctx context.Context, path string, append bool) (storagedriver.FileWriter, error) {
	fullPath := d.fullPath(path)

	if err := os.MkdirAll(filepath.Dir(fullPath), 0755); err != nil {
		return nil, fmt.Errorf("failed to create parent directories: %v", err)
	}

	return newFileWriter(d, path), nil
}

// Stat retrieves the FileInfo for the given path
func (d *driver) Stat(ctx context.Context, path string) (storagedriver.FileInfo, error) {
	fullPath := d.fullPath(path)

	fi, err := os.Stat(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, storagedriver.PathNotFoundError{Path: path}
		}
		return nil, err
	}

	return fileInfo{
		path:    path,
		size:    fi.Size(),
		modTime: fi.ModTime(),
		isDir:   fi.IsDir(),
	}, nil
}

// List returns a list of the objects that are direct descendants of the given path
func (d *driver) List(ctx context.Context, path string) ([]string, error) {
	fullPath := d.fullPath(path)

	entries, err := os.ReadDir(fullPath)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, storagedriver.PathNotFoundError{Path: path}
		}
		return nil, err
	}

	var keys []string
	for _, entry := range entries {
		keys = append(keys, filepath.Join(path, entry.Name()))
	}

	return keys, nil
}

// Move moves an object stored at sourcePath to destPath
func (d *driver) Move(ctx context.Context, sourcePath string, destPath string) error {
	source := d.fullPath(sourcePath)
	dest := d.fullPath(destPath)

	if err := os.MkdirAll(filepath.Dir(dest), 0755); err != nil {
		return fmt.Errorf("failed to create parent directories: %v", err)
	}

	if err := os.Rename(source, dest); err != nil {
		return fmt.Errorf("failed to move: %v", err)
	}

	return nil
}

// Delete recursively deletes all objects stored at "path"
func (d *driver) Delete(ctx context.Context, path string) error {
	fullPath := d.fullPath(path)

	if err := os.RemoveAll(fullPath); err != nil {
		return fmt.Errorf("failed to delete: %v", err)
	}

	return nil
}

// URLFor returns a URL which may be used to retrieve the content stored at the given path
func (d *driver) URLFor(ctx context.Context, path string, options map[string]interface{}) (string, error) {
	return "", storagedriver.ErrUnsupportedMethod{}
}

// Walk traverses a filesystem defined within driver, starting from the given path
func (d *driver) Walk(ctx context.Context, path string, f storagedriver.WalkFn) error {
	return storagedriver.WalkFallback(ctx, d, path, f)
}

// fullPath returns the absolute path
func (d *driver) fullPath(path string) string {
	return filepath.Join(d.rootDirectory, path)
}

// untarToDirectory unpacks a tar archive to the specified directory using the tar command
func (d *driver) untarToDirectory(r io.Reader, destDir string) error {
	cmd := exec.Command("tar", "-xf", "-", "-C", destDir)
	cmd.Stdin = r

	var stderr bytes.Buffer
	cmd.Stderr = &stderr

	if err := cmd.Run(); err != nil {
		return fmt.Errorf("tar command failed: %v, stderr: %s", err, stderr.String())
	}

	return nil
}

// tarDirectory creates a tar archive from the specified directory
func (d *driver) tarDirectory(srcDir string, w io.Writer) error {
	tw := tar.NewWriter(w)
	defer tw.Close()

	return filepath.Walk(srcDir, func(file string, fi os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		// Skip the root directory itself
		if file == srcDir {
			return nil
		}

		// Create tar header
		header, err := tar.FileInfoHeader(fi, fi.Name())
		if err != nil {
			return err
		}

		// Update the name to be relative to srcDir
		relPath, err := filepath.Rel(srcDir, file)
		if err != nil {
			return err
		}
		header.Name = filepath.ToSlash(relPath)

		// Write header
		if err := tw.WriteHeader(header); err != nil {
			return err
		}

		// If not a regular file, skip writing content
		if !fi.Mode().IsRegular() {
			return nil
		}

		// Open and write file content
		f, err := os.Open(file)
		if err != nil {
			return err
		}
		defer f.Close()

		if _, err := io.Copy(tw, f); err != nil {
			return err
		}

		return nil
	})
}
