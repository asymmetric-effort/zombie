/**
 * @file Observer.cpp
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Observability interface implementation for log and stats delivery
 *        over Unix domain sockets with protobuf-compatible wire format.
 */

#include "coffin/observability/Observer.h"
#include <algorithm>
#include <chrono>
#include <cstring>
#include <sys/socket.h>
#include <sys/un.h>
#include <unistd.h>

namespace coffin::observability {

namespace {

/**
 * @name encodeVarint
 * @brief Encode a uint64_t as a protobuf varint.
 * @param value The value to encode.
 * @param out Output vector to append bytes to.
 */
void encodeVarint(std::uint64_t value, std::vector<std::uint8_t>& out) {
    while (value > 0x7F) {
        out.push_back(static_cast<std::uint8_t>((value & 0x7F) | 0x80));
        value >>= 7;
    }
    out.push_back(static_cast<std::uint8_t>(value));
}

/**
 * @name encodeTag
 * @brief Encode a protobuf field tag (field number + wire type).
 * @param field_number Protobuf field number.
 * @param wire_type Wire type (0=varint, 2=length-delimited).
 * @param out Output vector to append bytes to.
 */
void encodeTag(int field_number, int wire_type, std::vector<std::uint8_t>& out) {
    encodeVarint(static_cast<std::uint64_t>((field_number << 3) | wire_type), out);
}

/**
 * @name encodeVarintField
 * @brief Encode a varint field (tag + varint value).
 * @param field_number Protobuf field number.
 * @param value The varint value.
 * @param out Output vector.
 */
void encodeVarintField(int field_number, std::uint64_t value, std::vector<std::uint8_t>& out) {
    if (value == 0) {
        return; // Proto3 default: skip zero values.
    }
    encodeTag(field_number, 0, out);
    encodeVarint(value, out);
}

/**
 * @name encodeBytesField
 * @brief Encode a length-delimited bytes field.
 * @param field_number Protobuf field number.
 * @param data Byte data.
 * @param len Length of data.
 * @param out Output vector.
 */
void encodeBytesField(int field_number, const void* data, std::size_t len,
                      std::vector<std::uint8_t>& out) {
    if (len == 0) {
        return; // Proto3 default: skip empty bytes.
    }
    encodeTag(field_number, 2, out);
    encodeVarint(len, out);
    auto* bytes = static_cast<const std::uint8_t*>(data);
    out.insert(out.end(), bytes, bytes + len);
}

/**
 * @name encodeStringField
 * @brief Encode a length-delimited string field.
 * @param field_number Protobuf field number.
 * @param str String to encode.
 * @param out Output vector.
 */
void encodeStringField(int field_number, const std::string& str,
                       std::vector<std::uint8_t>& out) {
    encodeBytesField(field_number, str.data(), str.size(), out);
}

/**
 * @name encodeSubmessageField
 * @brief Encode a submessage field (tag + length + content).
 * @param field_number Protobuf field number.
 * @param content Pre-serialized submessage bytes.
 * @param out Output vector.
 */
void encodeSubmessageField(int field_number, const std::vector<std::uint8_t>& content,
                           std::vector<std::uint8_t>& out) {
    if (content.empty()) {
        return;
    }
    encodeTag(field_number, 2, out);
    encodeVarint(content.size(), out);
    out.insert(out.end(), content.begin(), content.end());
}

/**
 * @name encodeBoolField
 * @brief Encode a boolean varint field.
 * @param field_number Protobuf field number.
 * @param value Boolean value.
 * @param out Output vector.
 */
void encodeBoolField(int field_number, bool value, std::vector<std::uint8_t>& out) {
    if (!value) {
        return; // Proto3 default: skip false.
    }
    encodeTag(field_number, 0, out);
    out.push_back(1);
}

} // anonymous namespace

/**
 * @name Observer
 * @brief Default constructor with no sockets configured.
 */
Observer::Observer() = default;

/**
 * @name ~Observer
 * @brief Destructor. Closes any open sockets.
 */
Observer::~Observer() {
    closeSocket(log_fd_);
    closeSocket(stats_fd_);
}

/**
 * @name Observer
 * @brief Move constructor.
 * @param other Source Observer.
 */
Observer::Observer(Observer&& other) noexcept
    : log_path_(std::move(other.log_path_))
    , stats_path_(std::move(other.stats_path_))
    , log_fd_(other.log_fd_)
    , stats_fd_(other.stats_fd_) {
    other.log_fd_ = -1;
    other.stats_fd_ = -1;
}

/**
 * @name operator=
 * @brief Move assignment.
 * @param other Source Observer.
 * @return Reference to this Observer.
 */
Observer& Observer::operator=(Observer&& other) noexcept {
    if (this != &other) {
        closeSocket(log_fd_);
        closeSocket(stats_fd_);
        log_path_ = std::move(other.log_path_);
        stats_path_ = std::move(other.stats_path_);
        log_fd_ = other.log_fd_;
        stats_fd_ = other.stats_fd_;
        other.log_fd_ = -1;
        other.stats_fd_ = -1;
    }
    return *this;
}

/**
 * @name setLogSocket
 * @brief Set the Unix domain socket path for log delivery.
 * @param path Path to the Unix domain socket.
 */
void Observer::setLogSocket(const std::string& path) {
    std::lock_guard<std::mutex> lock(mutex_);
    if (log_fd_ >= 0) {
        closeSocket(log_fd_);
    }
    log_path_ = path;
    log_fd_ = connectSocket(log_path_);
}

/**
 * @name setStatsSocket
 * @brief Set the Unix domain socket path for stats delivery.
 * @param path Path to the Unix domain socket.
 */
void Observer::setStatsSocket(const std::string& path) {
    std::lock_guard<std::mutex> lock(mutex_);
    if (stats_fd_ >= 0) {
        closeSocket(stats_fd_);
    }
    stats_path_ = path;
    stats_fd_ = connectSocket(stats_path_);
}

/**
 * @name sendLog
 * @brief Send a log entry to the log socket.
 * @param entry The log entry to send.
 */
void Observer::sendLog(const LogEntry& entry) {
    std::lock_guard<std::mutex> lock(mutex_);
    if (log_path_.empty()) {
        return; // No socket configured; silently do nothing.
    }
    auto data = serializeLogEntry(entry);
    // Prefix with 4-byte big-endian length for framing.
    std::vector<std::uint8_t> framed;
    framed.reserve(4 + data.size());
    auto len = static_cast<std::uint32_t>(data.size());
    framed.push_back(static_cast<std::uint8_t>((len >> 24) & 0xFF));
    framed.push_back(static_cast<std::uint8_t>((len >> 16) & 0xFF));
    framed.push_back(static_cast<std::uint8_t>((len >> 8) & 0xFF));
    framed.push_back(static_cast<std::uint8_t>(len & 0xFF));
    framed.insert(framed.end(), data.begin(), data.end());
    sendData(log_fd_, log_path_, framed);
}

/**
 * @name sendStats
 * @brief Send a stats message to the stats socket.
 * @param msg The stats message to send.
 */
void Observer::sendStats(const StatsMessage& msg) {
    std::lock_guard<std::mutex> lock(mutex_);
    if (stats_path_.empty()) {
        return; // No socket configured; silently do nothing.
    }
    auto data = serializeStatsMessage(msg);
    // Prefix with 4-byte big-endian length for framing.
    std::vector<std::uint8_t> framed;
    framed.reserve(4 + data.size());
    auto len = static_cast<std::uint32_t>(data.size());
    framed.push_back(static_cast<std::uint8_t>((len >> 24) & 0xFF));
    framed.push_back(static_cast<std::uint8_t>((len >> 16) & 0xFF));
    framed.push_back(static_cast<std::uint8_t>((len >> 8) & 0xFF));
    framed.push_back(static_cast<std::uint8_t>(len & 0xFF));
    framed.insert(framed.end(), data.begin(), data.end());
    sendData(stats_fd_, stats_path_, framed);
}

/**
 * @name logSocketPath
 * @brief Return the configured log socket path.
 * @return Log socket path, or empty string if not configured.
 */
const std::string& Observer::logSocketPath() const noexcept {
    return log_path_;
}

/**
 * @name statsSocketPath
 * @brief Return the configured stats socket path.
 * @return Stats socket path, or empty string if not configured.
 */
const std::string& Observer::statsSocketPath() const noexcept {
    return stats_path_;
}

/**
 * @name isLogConnected
 * @brief Check whether the log socket is currently connected.
 * @return True if connected.
 */
bool Observer::isLogConnected() const noexcept {
    return log_fd_ >= 0;
}

/**
 * @name isStatsConnected
 * @brief Check whether the stats socket is currently connected.
 * @return True if connected.
 */
bool Observer::isStatsConnected() const noexcept {
    return stats_fd_ >= 0;
}

/**
 * @name serializeLogEntry
 * @brief Serialize a LogEntry to protobuf-compatible wire format.
 *
 * Serializes as a LogRecord message:
 *   field 1 (int64): timestamp_unix_nano
 *   field 2 (enum/int32): severity
 *   field 3 (bytes): message
 *   field 4 (map<string, bytes>): structured_data with container_id and operation
 *
 * @param entry The log entry to serialize.
 * @return Serialized bytes.
 */
std::vector<std::uint8_t> Observer::serializeLogEntry(const LogEntry& entry) {
    std::vector<std::uint8_t> out;
    out.reserve(64 + entry.message.size());

    // Field 1: timestamp_unix_nano (int64, varint).
    encodeVarintField(1, static_cast<std::uint64_t>(entry.timestamp_unix_nano), out);

    // Field 2: severity (enum, varint).
    encodeVarintField(2, static_cast<std::uint64_t>(entry.severity), out);

    // Field 3: message (bytes).
    encodeBytesField(3, entry.message.data(), entry.message.size(), out);

    // Field 4: structured_data (map<string, bytes>).
    // Proto3 maps serialize as repeated submessages with key=1, value=2.
    if (!entry.container_id.empty()) {
        std::vector<std::uint8_t> map_entry;
        encodeStringField(1, "container_id", map_entry);
        encodeBytesField(2, entry.container_id.data(), entry.container_id.size(), map_entry);
        encodeSubmessageField(4, map_entry, out);
    }
    if (!entry.operation.empty()) {
        std::vector<std::uint8_t> map_entry;
        encodeStringField(1, "operation", map_entry);
        encodeBytesField(2, entry.operation.data(), entry.operation.size(), map_entry);
        encodeSubmessageField(4, map_entry, out);
    }

    return out;
}

/**
 * @name serializeStatsMessage
 * @brief Serialize a StatsMessage to protobuf-compatible wire format.
 *
 * Serializes as a StatsMessage:
 *   field 1 (bool): healthy
 *   field 2 (uint64): heartbeat
 *   field 3 (repeated StatsEntry): entries
 *
 * StatsEntry submessage:
 *   field 1 (bytes): key
 *   field 2 (StatsValue): value as uint64_value (field 4 in oneof)
 *
 * @param msg The stats message to serialize.
 * @return Serialized bytes.
 */
std::vector<std::uint8_t> Observer::serializeStatsMessage(const StatsMessage& msg) {
    std::vector<std::uint8_t> out;
    out.reserve(128);

    // Field 1: healthy (bool).
    encodeBoolField(1, msg.healthy, out);

    // Field 2: heartbeat (uint64).
    encodeVarintField(2, msg.heartbeat, out);

    // Built-in stats entries: memory, cpu, pid_count.
    // Each is a StatsEntry submessage (field 3).

    auto encodeStatsEntryUint64 = [&out](const std::string& key_str, std::uint64_t value) {
        if (value == 0) {
            return;
        }
        std::vector<std::uint8_t> entry;
        // StatsEntry.key (field 1, bytes).
        encodeBytesField(1, key_str.data(), key_str.size(), entry);
        // StatsEntry.value (field 2, submessage StatsValue).
        // StatsValue.uint64_value is field 4 (varint).
        std::vector<std::uint8_t> stats_value;
        encodeVarintField(4, value, stats_value);
        encodeSubmessageField(2, stats_value, entry);
        encodeSubmessageField(3, entry, out);
    };

    encodeStatsEntryUint64("memory_bytes", msg.memory_bytes);
    encodeStatsEntryUint64("cpu_usage_usec", msg.cpu_usage_usec);
    encodeStatsEntryUint64("pid_count", msg.pid_count);

    // Extra entries.
    for (const auto& extra : msg.extra_entries) {
        std::vector<std::uint8_t> entry;
        encodeBytesField(1, extra.key.data(), extra.key.size(), entry);
        std::vector<std::uint8_t> stats_value;
        encodeVarintField(4, extra.value, stats_value);
        encodeSubmessageField(2, stats_value, entry);
        encodeSubmessageField(3, entry, out);
    }

    return out;
}

/**
 * @name connectSocket
 * @brief Attempt to connect to a Unix domain socket.
 * @param path Socket path.
 * @return File descriptor on success, -1 on failure.
 */
int Observer::connectSocket(const std::string& path) {
    if (path.empty()) {
        return -1;
    }

    int fd = ::socket(AF_UNIX, SOCK_STREAM, 0);
    if (fd < 0) {
        return -1;
    }

    struct sockaddr_un addr {};
    addr.sun_family = AF_UNIX;
    if (path.size() >= sizeof(addr.sun_path)) {
        ::close(fd);
        return -1;
    }
    std::memcpy(addr.sun_path, path.c_str(), path.size() + 1);

    if (::connect(fd, reinterpret_cast<struct sockaddr*>(&addr), sizeof(addr)) != 0) {
        ::close(fd);
        return -1;
    }

    return fd;
}

/**
 * @name closeSocket
 * @brief Close a socket file descriptor.
 * @param fd Socket file descriptor to close.
 */
void Observer::closeSocket(int& fd) {
    if (fd >= 0) {
        ::close(fd);
        fd = -1;
    }
}

/**
 * @name sendData
 * @brief Send raw data to a socket, reconnecting on failure.
 * @param fd Reference to the socket fd (may be updated on reconnect).
 * @param path Socket path for reconnection.
 * @param data Data bytes to send.
 * @return True if data was sent successfully.
 */
bool Observer::sendData(int& fd, const std::string& path,
                        const std::vector<std::uint8_t>& data) {
    if (data.empty()) {
        return true;
    }

    // Try to send.
    if (fd >= 0) {
        ssize_t sent = ::send(fd, data.data(), data.size(), MSG_NOSIGNAL);
        if (sent == static_cast<ssize_t>(data.size())) {
            return true;
        }
        // Send failed; close and try reconnect.
        closeSocket(fd);
    }

    // Reconnect attempt.
    fd = connectSocket(path);
    if (fd < 0) {
        return false; // Silently fail.
    }

    ssize_t sent = ::send(fd, data.data(), data.size(), MSG_NOSIGNAL);
    if (sent != static_cast<ssize_t>(data.size())) {
        closeSocket(fd);
        return false;
    }

    return true;
}

} // namespace coffin::observability
