/**
 * @file FileDescriptor.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief RAII wrapper for Linux file descriptors.
 */

#ifndef COFFIN_NS_FILEDESCRIPTOR_H
#define COFFIN_NS_FILEDESCRIPTOR_H

#ifdef __linux__

namespace coffin::ns {

/**
 * @name FileDescriptor
 * @brief RAII wrapper that owns a Linux file descriptor and closes it on destruction.
 *
 * Move-only type. The wrapped file descriptor is closed automatically when
 * the FileDescriptor object goes out of scope.
 */
class FileDescriptor {
public:
    /**
     * @name FileDescriptor
     * @brief Construct an empty wrapper.
     */
    FileDescriptor();

    /**
     * @name FileDescriptor
     * @brief Construct from a raw file descriptor.
     * @param descriptor The raw file descriptor to own.
     */
    explicit FileDescriptor(int descriptor) noexcept;

    /**
     * @name ~FileDescriptor
     * @brief Close the owned file descriptor if valid.
     */
    ~FileDescriptor();

    /// @name FileDescriptor
    /// @brief Not copyable, because it owns its descriptor.
    FileDescriptor(const FileDescriptor&) = delete;

    /// @name operator=
    /// @brief Not copyable, because it owns its descriptor.
    FileDescriptor& operator=(const FileDescriptor&) = delete;

    /**
     * @name FileDescriptor
     * @brief Move constructor. Transfers ownership of the file descriptor.
     * @param other The source FileDescriptor to move from.
     */
    FileDescriptor(FileDescriptor&& other) noexcept;

    /**
     * @name operator=
     * @brief Move assignment. Closes any currently owned descriptor and takes ownership.
     * @param other The source FileDescriptor to move from.
     * @return Reference to this.
     */
    FileDescriptor& operator=(FileDescriptor&& other) noexcept;

    /**
     * @name get
     * @brief Return the raw file descriptor value.
     * @return The raw file descriptor, or -1 if empty.
     */
    [[nodiscard]] int get() const noexcept;

    /**
     * @name valid
     * @brief Check whether this wrapper holds a valid file descriptor.
     * @return True if the file descriptor is >= 0.
     */
    [[nodiscard]] bool valid() const noexcept;

    /**
     * @name release
     * @brief Release ownership of the file descriptor without closing it.
     * @return The raw file descriptor.
     */
    int release() noexcept;

    /**
     * @name close
     * @brief Close the file descriptor and reset to -1.
     */
    void close() noexcept;

private:
    /// @name fd_
    /// @brief The owned file descriptor.
    int fd_ = -1;
};

}  // namespace coffin::ns

#endif  // __linux__
#endif  // COFFIN_NS_FILEDESCRIPTOR_H
