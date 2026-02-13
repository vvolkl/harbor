# Unpack Storage Driver

This is a custom storage driver for Harbor that unpacks blob content to directories on write and tars them back on read.

## Overview

The unpack storage driver provides a unique approach to blob storage:

- **On Write (PutContent)**: When a blob is stored, the driver unpacks the tar content to a directory structure
- **On Read (GetContent/Reader)**: When a blob is retrieved, the driver tars the directory back into a blob

This allows you to:
- Inspect blob contents easily on the filesystem
- Run custom processing on unpacked content
- Store blobs in an unpacked, human-readable format

## How It Works

### Storage Flow

1. **Storing a Blob**:
   - Client pushes a blob (tar archive) to Harbor
   - The unpack driver receives the tar content
   - Driver unpacks the tar to a directory at `<rootdirectory>/<blob-path>/`
   - Each file in the tar becomes a file in the directory

2. **Retrieving a Blob**:
   - Client requests a blob from Harbor
   - The unpack driver reads the directory at `<rootdirectory>/<blob-path>/`
   - Driver creates a tar archive from the directory contents
   - Returns the tar archive to the client

### Example

For a blob stored at path `docker/registry/v2/blobs/sha256/ab/abc123...`:

```
Before (traditional storage):
/storage/docker/registry/v2/blobs/sha256/ab/abc123.../data  (binary tar file)

After (unpack storage):
/storage/docker/registry/v2/blobs/sha256/ab/abc123.../
  ├── file1.txt
  ├── file2.json
  └── subdir/
      └── file3.bin
```

## Configuration

To use the unpack storage driver, configure your Harbor registry with the following storage settings:

### In `harbor.yml`:

```yaml
storage_service:
  unpack:
    rootdirectory: /storage
```

### In registry configuration (typically `/etc/registry/config.yml`):

```yaml
storage:
  unpack:
    rootdirectory: /storage
```

## Parameters

- `rootdirectory` (required): The root directory where unpacked blobs will be stored

## Implementation Details

### Mock Command

Currently, the driver uses the standard `tar` command to unpack blobs:

```bash
tar -xf - -C <destination-directory>
```

This serves as a mock for your custom unpacking command. You can replace this with your own command that:
- Takes a blob as input (via stdin or file)
- Unpacks it to a directory
- Includes the hash in the directory structure

### Customization

To use your own custom command instead of `tar`, modify the `untarToDirectory` function in `driver.go`:

```go
func (d *driver) untarToDirectory(r io.Reader, destDir string) error {
    // Replace with your custom command
    cmd := exec.Command("your-custom-unpack-command", "--output", destDir)
    cmd.Stdin = r
    
    var stderr bytes.Buffer
    cmd.Stderr = &stderr
    
    if err := cmd.Run(); err != nil {
        return fmt.Errorf("unpack command failed: %v, stderr: %s", err, stderr.String())
    }
    
    return nil
}
```

Similarly, modify `tarDirectory` to use your custom packing command.

## Limitations

- **Performance**: Unpacking and repacking on every read/write operation may be slower than traditional blob storage
- **Storage Space**: Unpacked directories may use more space than compressed tar archives
- **Concurrency**: Multiple concurrent writes to the same path should be avoided

## Testing

To test the driver:

1. Build Harbor with the custom driver included
2. Configure Harbor to use the `unpack` storage driver
3. Push a container image to Harbor
4. Check the storage directory to see unpacked blob contents
5. Pull the image to verify it works correctly

## Future Enhancements

Potential improvements:
- Add caching to avoid re-tarring on every read
- Support for custom compression formats
- Metadata storage for faster stat operations
- Background processing of unpacked content

