# Custom Unpack Storage Driver for Harbor

This guide explains how to use the custom "unpack" storage driver that has been implemented for Harbor.

## Overview

The unpack storage driver is a custom storage backend that:
- **Unpacks blob content to directories** when storing (using `tar -xf`)
- **Repacks directories to tar archives** when retrieving
- Allows easy inspection and processing of blob contents on the filesystem

## What Was Implemented

### Files Created

1. **Driver Implementation** (`src/registryctl/storage/driver/unpack/driver.go`)
   - Main driver implementing the Docker Distribution `StorageDriver` interface
   - Handles blob storage/retrieval with unpack/repack logic
   - Uses `tar` command to unpack blobs to directories

2. **FileInfo Helper** (`src/registryctl/storage/driver/unpack/fileinfo.go`)
   - Implements the `FileInfo` interface for file metadata

3. **FileWriter Helper** (`src/registryctl/storage/driver/unpack/filewriter.go`)
   - Implements the `FileWriter` interface for writing blobs

4. **Tests** (`src/registryctl/storage/driver/unpack/driver_test.go`)
   - Unit tests demonstrating the driver functionality
   - Tests unpack/repack round-trip

5. **Documentation**
   - README.md - Detailed driver documentation
   - example-config.yml - Example configuration
   - This guide

### Integration

The driver is registered in `src/registryctl/main.go` so it's automatically available when Harbor starts.

## How It Works

### Storage Flow

```
┌─────────────────┐
│  Docker Client  │
└────────┬────────┘
         │ Push blob (tar)
         ▼
┌─────────────────┐
│  Harbor/Registry│
└────────┬────────┘
         │
         ▼
┌─────────────────────────────────────┐
│  Unpack Storage Driver              │
│  1. Receives tar blob               │
│  2. Runs: tar -xf - -C <dir>        │
│  3. Stores unpacked files           │
└─────────────────────────────────────┘
         │
         ▼
┌─────────────────────────────────────┐
│  Filesystem                         │
│  /storage/docker/registry/v2/...    │
│    ├── file1.txt                    │
│    ├── file2.json                   │
│    └── subdir/                      │
│        └── file3.bin                │
└─────────────────────────────────────┘
```

### Retrieval Flow

```
┌─────────────────┐
│  Docker Client  │
└────────▲────────┘
         │ Receive blob (tar)
         │
┌────────┴────────┐
│  Harbor/Registry│
└────────▲────────┘
         │
         │
┌────────┴────────────────────────────┐
│  Unpack Storage Driver              │
│  1. Reads directory                 │
│  2. Creates tar archive in memory   │
│  3. Returns tar blob                │
└─────────────────────────────────────┘
         │
         ▲
┌────────┴────────────────────────────┐
│  Filesystem                         │
│  /storage/docker/registry/v2/...    │
│    ├── file1.txt                    │
│    ├── file2.json                   │
│    └── subdir/                      │
│        └── file3.bin                │
└─────────────────────────────────────┘
```

## Configuration

### Option 1: Using harbor.yml

Edit your `harbor.yml` (or `make/harbor.yml.tmpl`):

```yaml
# Uncomment and configure storage_service
storage_service:
  # Use the custom unpack driver
  unpack:
    rootdirectory: /storage
```

### Option 2: Direct Registry Configuration

Edit the registry configuration file (typically `/etc/registry/config.yml` or generated from Harbor):

```yaml
version: 0.1
storage:
  unpack:
    rootdirectory: /storage
  cache:
    blobdescriptor: inmemory
  delete:
    enabled: true
```

## Building and Running

### Build Harbor with the Custom Driver

```bash
# The driver is already integrated, just build Harbor normally
cd /path/to/harbor
make install GOBUILDTAGS="include_oss include_gcs" COMPILETAG=compile_golangimage
```

### Run Tests

```bash
cd src/registryctl/storage/driver/unpack
go test -v
```

## Customizing the Unpack Command

The current implementation uses `tar -xf` as a mock. To use your own custom command:

### Edit `driver.go`

Find the `untarToDirectory` function and replace it with your custom command:

```go
func (d *driver) untarToDirectory(r io.Reader, destDir string) error {
    // Example: Custom unpack command that includes hash in directory structure
    cmd := exec.Command("my-custom-unpack", 
        "--output", destDir,
        "--include-hash",
        "--format", "custom")
    cmd.Stdin = r
    
    var stderr bytes.Buffer
    cmd.Stderr = &stderr
    
    if err := cmd.Run(); err != nil {
        return fmt.Errorf("custom unpack failed: %v, stderr: %s", err, stderr.String())
    }
    
    return nil
}
```

Similarly, update `tarDirectory` for your custom pack command.

## Example Usage

### 1. Start Harbor with Unpack Driver

```bash
# Configure harbor.yml to use unpack driver
# Then start Harbor
docker-compose up -d
```

### 2. Push an Image

```bash
docker tag myimage:latest localhost/library/myimage:latest
docker push localhost/library/myimage:latest
```

### 3. Inspect Unpacked Content

```bash
# Navigate to storage directory
cd /data/registry/docker/registry/v2/blobs/sha256/

# You'll see directories instead of blob files
ls -la ab/abc123.../
# Output: file1.txt, file2.json, subdir/, etc.
```

### 4. Pull the Image

```bash
docker pull localhost/library/myimage:latest
# The driver automatically repacks the directory to a tar blob
```

## Advantages

1. **Easy Inspection**: Blob contents are visible as regular files
2. **Custom Processing**: Run scripts on unpacked content
3. **Debugging**: Easier to debug blob content issues
4. **Integration**: Can integrate with file-based tools

## Limitations

1. **Performance**: Slower than direct blob storage due to pack/unpack overhead
2. **Storage**: May use more disk space for unpacked content
3. **Concurrency**: Not optimized for high-concurrency scenarios

## Next Steps

- Replace `tar` command with your custom unpack/pack commands
- Add caching layer to improve read performance
- Implement background processing of unpacked content
- Add metrics and monitoring

