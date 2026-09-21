/**
 * Finding resources by what people type into a search field.
 */

const normaliseForSearch = (text) => (text || '').trim().toLowerCase();

/**
 * Keeps the resources whose name contains the typed text, ignoring case.
 * An empty search keeps every resource. When the text is exactly the name of a resource,
 * as it is after picking a suggestion, only resources with that exact name are kept, so
 * "srv-cpu-1" does not also keep "srv-cpu-10".
 * @param {Array} resources - The resources to search
 * @param {string} searchText - What was typed
 * @returns {Array} The matching resources, in their original order
 */
export const filterResourcesByName = (resources, searchText) => {
  const wanted = normaliseForSearch(searchText);
  if (!wanted) return resources;

  const exactMatches = resources.filter((resource) => normaliseForSearch(resource.name) === wanted);
  if (exactMatches.length > 0) return exactMatches;

  return resources.filter((resource) => normaliseForSearch(resource.name).includes(wanted));
};

/**
 * Tells whether a resource matches what was typed, looking at its name, hardware
 * specifications, type, location and the resource it belongs to, ignoring case.
 * Every typed word has to appear somewhere, so "gpu a100" narrows "gpu" down further.
 * @param {Object} resource - The resource to test
 * @param {string} searchText - What was typed
 * @param {string} [typeName] - The resource's type name, when already resolved
 * @returns {boolean} true when the resource matches
 */
export const matchesResourceSearch = (resource, searchText, typeName = '') => {
  const words = normaliseForSearch(searchText).split(/\s+/).filter(Boolean);
  if (words.length === 0) return true;
  const searchableText = normaliseForSearch(
    [resource.name, resource.specs, typeName || resource.typeName, resource.location, resource.parentName]
      .filter(Boolean)
      .join(' ')
  );
  return words.every((word) => searchableText.includes(word));
};
