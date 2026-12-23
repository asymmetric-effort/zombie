/**
 * @file Container.h
 * @copyright Copyright (c) 2024 Asymmetric Effort. MIT License.
 *
 * @brief Container representation for libcoffin.
 */

#ifndef COFFIN_CONTAINER_CONTAINER_H
#define COFFIN_CONTAINER_CONTAINER_H

#include "coffin/oci/Bundle.h"
#ifdef __linux__
#include "coffin/ns/NamespaceManager.h"
#endif
#include <memory>
#include <string>

namespace coffin::container {

/**
 * @name ContainerState
 * @brief Enumerates the possible lifecycle states of a container.
 */
enum class ContainerState {
    Created, ///< Container has been created but not started.
    Running, ///< Container is running.
    Stopped  ///< Container has been stopped.
};

/**
 * @name stateToString
 * @brief Convert a ContainerState enum to its string representation.
 * @param state The container state to convert.
 * @return String representation of the state.
 */
[[nodiscard]] const char* stateToString(ContainerState state) noexcept;

/**
 * @name Container
 * @brief Represents a container with an ID, state, and OCI bundle.
 *
 * A container is a logical construct that tracks lifecycle state and
 * references an OCI bundle. Actual process spawning is deferred to
 * later stories.
 */
class Container {
public:
    /**
     * @name Container
     * @brief Construct a container from an ID and an OCI bundle.
     * @param id Unique container identifier.
     * @param bundle The OCI bundle for this container.
     */
    Container(std::string id, oci::Bundle bundle);

    /**
     * @name ~Container
     * @brief Default destructor (Rule of Zero).
     */
    ~Container() = default;

    Container(const Container&) = delete;
    Container& operator=(const Container&) = delete;
    Container(Container&&) = default;
    Container& operator=(Container&&) = default;

    /**
     * @name id
     * @brief Return the container identifier.
     * @return Container identifier string.
     */
    [[nodiscard]] const std::string& id() const noexcept;

    /**
     * @name state
     * @brief Return the current container state.
     * @return Current ContainerState.
     */
    [[nodiscard]] ContainerState state() const noexcept;

    /**
     * @name bundle
     * @brief Return a const reference to the OCI bundle.
     * @return Const reference to the OCI bundle.
     */
    [[nodiscard]] const oci::Bundle& bundle() const noexcept;

    /**
     * @name start
     * @brief Transition the container from Created to Running state.
     * @throws coffin::CoffinException if the container is not in Created state.
     */
    void start();

    /**
     * @name stop
     * @brief Transition the container to Stopped state.
     * @throws coffin::CoffinException if the container is not in Running state.
     */
    void stop();

    /**
     * @name kill
     * @brief Send a signal to the container (placeholder).
     * @param signal Signal number to send.
     * @throws coffin::CoffinException if the container is not in Running state.
     */
    void kill(int signal);

private:
    std::string id_;         ///< Unique container identifier.
    ContainerState state_;   ///< Current lifecycle state.
    oci::Bundle bundle_;     ///< OCI bundle for this container.
#ifdef __linux__
    std::unique_ptr<ns::NamespaceManager> ns_manager_; ///< Namespace manager for this container.
#endif
};

} // namespace coffin::container

#endif // COFFIN_CONTAINER_CONTAINER_H
