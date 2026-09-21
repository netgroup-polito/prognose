/**
 * Working out whether a resource is free for a period from the bookings already loaded.
 */
import { findChildResources } from './resourceRelations';

export const AVAILABILITY = {
  INCOMPLETE: 'incomplete',
  CHECKING: 'checking',
  FREE: 'free',
  BUSY: 'busy',
  UNKNOWN: 'unknown',
  TAKEN: 'taken'
};

const collectDescendantIds = (resource, allResources, collected) => {
  findChildResources(resource, allResources).forEach((child) => {
    if (collected.has(child.id)) return;
    collected.add(child.id);
    collectDescendantIds(child, allResources, collected);
  });
};

/**
 * Collects the resources whose bookings block the given one, following the same rule as
 * the backend: the resource itself, every resource above it and every resource below it.
 * Resources that merely share a parent do not block each other.
 * @param {number} resourceId - The resource being booked
 * @param {Array<Object>} allResources - Every resource known to the caller
 * @returns {Set<number>} Identifiers of the blocking resources, including the resource itself
 */
export const collectBlockingResourceIds = (resourceId, allResources) => {
  const blocking = new Set([resourceId]);
  const resourcesById = new Map(allResources.map((candidate) => [candidate.id, candidate]));
  const resource = resourcesById.get(resourceId);
  if (!resource) return blocking;

  let parentId = resource.parentId;
  while (parentId && !blocking.has(parentId)) {
    blocking.add(parentId);
    const parent = resourcesById.get(parentId);
    parentId = parent ? parent.parentId : null;
  }

  collectDescendantIds(resource, allResources, blocking);
  return blocking;
};

/**
 * Finds the loaded bookings that overlap a period on a resource or on anything blocking it.
 * @param {Object} input - Everything the check depends on
 * @param {number} input.resourceId - The resource being booked
 * @param {Date} input.start - Start of the period
 * @param {Date} input.end - End of the period
 * @param {Array<Object>} input.bookings - The bookings known to the caller
 * @param {Array<Object>} input.allResources - Every resource known to the caller
 * @param {number} [input.ignoredBookingId] - A booking to leave out, such as the one being edited
 * @returns {Array<Object>} The overlapping bookings, earliest first
 */
export const findConflictingBookings = ({ resourceId, start, end, bookings, allResources, ignoredBookingId }) => {
  if (!resourceId || !start || !end) return [];
  const startTime = new Date(start).getTime();
  const endTime = new Date(end).getTime();
  if (!(endTime > startTime)) return [];

  const blockingIds = collectBlockingResourceIds(resourceId, allResources);
  return bookings
    .filter((booking) => booking.id !== ignoredBookingId && blockingIds.has(booking.resourceId))
    .filter((booking) => new Date(booking.start).getTime() < endTime && new Date(booking.end).getTime() > startTime)
    .sort((first, second) => new Date(first.start) - new Date(second.start));
};
