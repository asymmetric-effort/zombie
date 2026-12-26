/**
 * @file Observer.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Observability interface for sending log and stats messages
 *        over Unix domain sockets in a protobuf-compatible binary format.
 */

#ifndef COFFIN_OBSERVABILITY_OBSERVER_H
#define COFFIN_OBSERVABILITY_OBSERVER_H

#include <cstdint>
#include <mutex>
#include <string>
#include <vector>

namespace coffin::observability {

/**
 * @name Severity
 * @brief Log severity levels matching the proto/log/log.proto Severity enum.
 */
enum class Severity : std::uint8_t {
    Unspecified = 0,
    Emergency = 1,
    Alert = 2,
    Critical = 3,
    Error = 4,
    Warning = 5,
    Notice = 6,
    Informational = 7,
    Debug = 8
};

/**
 * @name LogEntry
 * @brief A single log entry matching proto/log/log.proto LogRecord.
 */
struct LogEntry {
    std::int64_t timestamp_unix_nano = 0;         ///< Timestamp in nanoseconds since epoch.
    Severity severity = Severity::Informational;  ///< Severity level.
    std::vector<std::uint8_t> message;            ///< Log message bytes.
    std::string container_id;                     ///< Container identifier.
    std::string operation;                        ///< Operation name (e.g. "create", "start").
};

/**
 * @name StatsEntry
 * @brief A single stats entry matching proto/stats/stats.proto StatsEntry.
 */
struct StatsEntry {
    std::vector<std::uint8_t> key;  ///< Metric key bytes.
    std::uint64_t value = 0;        ///< Metric value (uint64 for simplicity).
};

/**
 * @name StatsMessage
 * @brief Container stats message matching proto/stats/stats.proto StatsMessage.
 */
struct StatsMessage {
    std::string container_id;               ///< Container identifier.
    bool healthy = true;                    ///< Health flag.
    std::uint64_t heartbeat = 0;            ///< Heartbeat counter.
    std::uint64_t memory_bytes = 0;         ///< Memory usage in bytes.
    std::uint64_t cpu_usage_usec = 0;       ///< CPU usage in microseconds.
    std::uint64_t pid_count = 0;            ///< Number of processes.
    std::vector<StatsEntry> extra_entries;  ///< Additional stats entries.
};

/**
 * @name Observer
 * @brief Sends protobuf-compatible log entries and stats messages over
 *        Unix domain sockets to zombie-logs and zombie-stats.
 *
 * Socket paths are configurable. If a socket is unavailable, the Observer
 * silently disables sending (no errors propagated to container operations).
 * RAII socket management with automatic reconnection on send failure.
 *
 * The binary format is a manual protobuf-compatible serialization (wire
 * format) so that the Go side can deserialize using standard protobuf
 * libraries.
 */
class Observer {
public:
    /**
     * @name Observer
     * @brief Default constructor with no sockets configured.
     */
    Observer();

    /**
     * @name ~Observer
     * @brief Destructor. Closes any open sockets.
     */
    ~Observer();

    Observer(const Observer&) = delete;
    Observer& operator=(const Observer&) = delete;
    Observer(Observer&&) = delete;
    Observer& operator=(Observer&&) = delete;

    /**
     * @name setLogSocket
     * @brief Set the Unix domain socket path for log delivery.
     * @param path Path to the Unix domain socket.
     */
    void setLogSocket(const std::string& path);

    /**
     * @name setStatsSocket
     * @brief Set the Unix domain socket path for stats delivery.
     * @param path Path to the Unix domain socket.
     */
    void setStatsSocket(const std::string& path);

    /**
     * @name sendLog
     * @brief Send a log entry to the log socket.
     * @param entry The log entry to send.
     *
     * Silently does nothing if the socket is not configured or unreachable.
     */
    void sendLog(const LogEntry& entry);

    /**
     * @name sendStats
     * @brief Send a stats message to the stats socket.
     * @param msg The stats message to send.
     *
     * Silently does nothing if the socket is not configured or unreachable.
     */
    void sendStats(const StatsMessage& msg);

    /**
     * @name logSocketPath
     * @brief Return the configured log socket path.
     * @return Log socket path, or empty string if not configured.
     */
    [[nodiscard]] const std::string& logSocketPath() const noexcept;

    /**
     * @name statsSocketPath
     * @brief Return the configured stats socket path.
     * @return Stats socket path, or empty string if not configured.
     */
    [[nodiscard]] const std::string& statsSocketPath() const noexcept;

    /**
     * @name isLogConnected
     * @brief Check whether the log socket is currently connected.
     * @return True if connected.
     */
    [[nodiscard]] bool isLogConnected() const noexcept;

    /**
     * @name isStatsConnected
     * @brief Check whether the stats socket is currently connected.
     * @return True if connected.
     */
    [[nodiscard]] bool isStatsConnected() const noexcept;

    /**
     * @name serializeLogEntry
     * @brief Serialize a LogEntry to protobuf-compatible wire format.
     * @param entry The log entry to serialize.
     * @return Serialized bytes.
     */
    [[nodiscard]] static std::vector<std::uint8_t> serializeLogEntry(const LogEntry& entry);

    /**
     * @name serializeStatsMessage
     * @brief Serialize a StatsMessage to protobuf-compatible wire format.
     * @param msg The stats message to serialize.
     * @return Serialized bytes.
     */
    [[nodiscard]] static std::vector<std::uint8_t> serializeStatsMessage(const StatsMessage& msg);

private:
    /**
     * @name connectSocket
     * @brief Attempt to connect to a Unix domain socket.
     * @param path Socket path.
     * @return File descriptor on success, -1 on failure.
     */
    static int connectSocket(const std::string& path);

    /**
     * @name closeSocket
     * @brief Close a socket file descriptor.
     * @param descriptor Socket file descriptor to close.
     */
    static void closeSocket(int& descriptor);

    /**
     * @name sendData
     * @brief Send raw data to a socket, reconnecting on failure.
     * @param descriptor Reference to the socket descriptor (may be updated on reconnect).
     * @param path Socket path for reconnection.
     * @param data Data bytes to send.
     * @return True if data was sent successfully.
     */
    static bool sendData(int& descriptor, const std::string& path, const std::vector<std::uint8_t>& data);

    std::mutex mutex_;        ///< Protects socket state.
    std::string log_path_;    ///< Log socket path.
    std::string stats_path_;  ///< Stats socket path.
    int log_fd_ = -1;         ///< Log socket file descriptor.
    int stats_fd_ = -1;       ///< Stats socket file descriptor.
};

}  // namespace coffin::observability

#endif  // COFFIN_OBSERVABILITY_OBSERVER_H
