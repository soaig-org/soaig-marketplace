# shellcheck shell=sh
# Without the libraries of its package, gzip still works with the one of the image, only
# slower: nothing else would tell. Sourced by tests/stack.sh.

# maps LIBRARY: a worker of the gateway loaded it from a package.
maps() { compose exec -T gateway sh -c "cat /proc/[0-9]*/maps 2> /dev/null" | grep -q "/var/lib/soaig/.*/lib/$1"; }

with_plugin '  - { name: compressed, plugin: compression, route: orders }'
for library in libz.so.1 libbrotlienc.so.1 libzstd.so.1; do
  wait_for 20 "the gateway does not use $library of the package" maps "$library"
done
echo "ok: the gateway compresses with the libraries of the package"
