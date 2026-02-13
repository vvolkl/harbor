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
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDriverBasicOperations(t *testing.T) {
	// Create a temporary directory for testing
	tmpDir, err := os.MkdirTemp("", "unpack-driver-test-*")
	require.NoError(t, err)
	defer os.RemoveAll(tmpDir)

	// Create driver
	params := map[string]interface{}{
		"rootdirectory": tmpDir,
	}
	driver, err := FromParameters(params)
	require.NoError(t, err)
	require.NotNil(t, driver)

	ctx := context.Background()

	// Create a simple tar archive with test content
	tarContent := createTestTar(t, map[string]string{
		"file1.txt":        "Hello, World!",
		"file2.txt":        "Test content",
		"subdir/file3.txt": "Nested file",
	})

	// Test PutContent - should unpack the tar
	// Use a path that starts with / as required by the base driver
	testPath := "/test/blob/sha256/abc123"
	err = driver.PutContent(ctx, testPath, tarContent)
	require.NoError(t, err)

	// Verify the directory was created and files were unpacked
	fullPath := filepath.Join(tmpDir, testPath)
	assert.DirExists(t, fullPath)
	assert.FileExists(t, filepath.Join(fullPath, "file1.txt"))
	assert.FileExists(t, filepath.Join(fullPath, "file2.txt"))
	assert.FileExists(t, filepath.Join(fullPath, "subdir", "file3.txt"))

	// Verify file contents
	content, err := os.ReadFile(filepath.Join(fullPath, "file1.txt"))
	require.NoError(t, err)
	assert.Equal(t, "Hello, World!", string(content))

	// Test GetContent - should tar the directory back
	retrievedContent, err := driver.GetContent(ctx, testPath)
	require.NoError(t, err)
	assert.NotEmpty(t, retrievedContent)

	// Verify the retrieved content is a valid tar archive
	files := extractTarFiles(t, retrievedContent)
	assert.Contains(t, files, "file1.txt")
	assert.Contains(t, files, "file2.txt")
	assert.Contains(t, files, "subdir/file3.txt")
	assert.Equal(t, "Hello, World!", files["file1.txt"])

	// Test Stat
	fileInfo, err := driver.Stat(ctx, testPath)
	require.NoError(t, err)
	assert.Equal(t, testPath, fileInfo.Path())
	assert.True(t, fileInfo.IsDir())

	// Test Delete
	err = driver.Delete(ctx, testPath)
	require.NoError(t, err)
	assert.NoDirExists(t, fullPath)
}

func TestDriverName(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "unpack-driver-test-*")
	require.NoError(t, err)
	defer os.RemoveAll(tmpDir)

	params := map[string]interface{}{
		"rootdirectory": tmpDir,
	}
	driver, err := FromParameters(params)
	require.NoError(t, err)

	assert.Equal(t, "unpack", driver.Name())
}

// Helper function to create a tar archive from a map of filename -> content
func createTestTar(t *testing.T, files map[string]string) []byte {
	var buf bytes.Buffer
	tw := tar.NewWriter(&buf)

	for name, content := range files {
		hdr := &tar.Header{
			Name: name,
			Mode: 0644,
			Size: int64(len(content)),
		}
		err := tw.WriteHeader(hdr)
		require.NoError(t, err)

		_, err = tw.Write([]byte(content))
		require.NoError(t, err)
	}

	err := tw.Close()
	require.NoError(t, err)

	return buf.Bytes()
}

// Helper function to extract files from a tar archive
func extractTarFiles(t *testing.T, tarContent []byte) map[string]string {
	files := make(map[string]string)
	tr := tar.NewReader(bytes.NewReader(tarContent))

	for {
		hdr, err := tr.Next()
		if err != nil {
			break
		}

		if hdr.Typeflag == tar.TypeReg {
			var buf bytes.Buffer
			_, err := buf.ReadFrom(tr)
			require.NoError(t, err)
			files[hdr.Name] = buf.String()
		}
	}

	return files
}
