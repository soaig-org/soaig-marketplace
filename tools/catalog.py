#!/usr/bin/env -S uv run --locked --script
# /// script
# requires-python = ">=3.12"
# dependencies = ["cryptography==46.0.3", "pyyaml==6.0.3"]
# ///
"""Makes marketplace.json from plugins.yaml, and checks what it lists.

catalog.py compile --platform NAME --output DIR   builds the programs of the new versions
catalog.py build --key FILE --output DIR   packs the versions that are not published yet
catalog.py verify --key FILE               downloads each package, and checks its signature
"""

import argparse
import base64
import hashlib
import json
import shutil
import subprocess
import sys
import tarfile
import tempfile
import urllib.request
from datetime import UTC, datetime
from functools import partial
from pathlib import Path
from xml.etree import ElementTree

import yaml
from cryptography.exceptions import InvalidSignature
from cryptography.hazmat.primitives.serialization import load_pem_public_key

RELEASES = "https://github.com/soaig-org/soaig-marketplace/releases/download"
PLATFORMS = ("linux/amd64", "linux/arm64")
LOGO_MAX_SIZE = 16 * 1024
SBOM = "sbom.spdx.json"


class Refused(Exception):
    """A plugin that cannot be published, and why."""


def git(folder, *args):
    subprocess.run(["git", "-C", folder, *args], check=True, stdout=subprocess.DEVNULL)


def fetch(plugin, version, folder):
    """Puts the commit of a version in a folder."""
    git(folder, "init", "--quiet")
    git(folder, "fetch", "--quiet", "--depth=1", version.get("repository", plugin["repository"]), version["commit"])
    git(folder, "checkout", "--quiet", "FETCH_HEAD")


def commit_date(folder):
    """Date of the commit that fetch put in a folder, in UTC."""
    command = ["git", "-C", folder, "show", "--no-patch", "--format=%ct", "HEAD"]
    seconds = int(subprocess.run(command, check=True, capture_output=True, text=True).stdout)
    return datetime.fromtimestamp(seconds, UTC).strftime("%Y-%m-%dT%H:%M:%SZ")


def scanned(file):
    """Returns the packages and the relationships that the build found in the files of a
    plugin. A plugin in Lua only is not built: it brings nothing but its own code."""
    if not file.is_file():
        return [], [], []
    found = json.loads(file.read_text())["predicate"]
    # What the scanner calls the root is the folder that it read. The plugin takes its place.
    roots = {r["relatedSpdxElement"] for r in found["relationships"] if r["relationshipType"] == "DESCRIBES"}
    packages = [package for package in found["packages"] if package["SPDXID"] not in roots]
    names = {package["SPDXID"] for package in packages}
    relationships = [r for r in found["relationships"] if {r["spdxElementId"], r["relatedSpdxElement"]} <= names]
    return packages, relationships, found["creationInfo"]["creators"]


def write_sbom(folder, plugin, version, release, platform, created):
    """Writes the SBOM of a package in its folder, in SPDX. The same commit always gives the
    same text, or a run that starts again would sign another package."""
    packages, relationships, creators = scanned(folder / SBOM)
    root = {
        "SPDXID": "SPDXRef-Plugin",
        "name": f"soaig-plugin-{plugin['name']}",
        "versionInfo": version["version"],
        "downloadLocation": f"git+{version.get('repository', plugin['repository'])}@{version['commit']}#{plugin['path']}",
        "filesAnalyzed": False,
        "licenseConcluded": "NOASSERTION",
        "licenseDeclared": plugin["license"],
        "copyrightText": "NOASSERTION",
    }
    contains = [
        {"spdxElementId": root["SPDXID"], "relationshipType": "CONTAINS", "relatedSpdxElement": package["SPDXID"]}
        for package in packages
    ]
    describes = {"spdxElementId": "SPDXRef-DOCUMENT", "relationshipType": "DESCRIBES", "relatedSpdxElement": root["SPDXID"]}
    document = {
        "spdxVersion": "SPDX-2.3",
        "dataLicense": "CC0-1.0",
        "SPDXID": "SPDXRef-DOCUMENT",
        "name": f"{release}-{platform}",
        "documentNamespace": f"{RELEASES}/{release}/{sbom_name(release, platform)}",
        "creationInfo": {"created": created, "creators": sorted({*creators, "Tool: catalog.py"})},
        "packages": [root, *packages],
        "relationships": [describes, *contains, *relationships],
    }
    (folder / SBOM).write_text(json.dumps(document, indent=2, ensure_ascii=False) + "\n")


def sbom_name(release, platform):
    """Name of the SBOM of a package in the release, next to its archive."""
    return f"{release}-{platform.replace('/', '-')}.spdx.json"


def pack(source, release, platform, key, output):
    """Makes the signed archive of a plugin, and a copy of its SBOM to download. Returns its
    entry in the catalog."""
    folder = output / release
    folder.mkdir(parents=True, exist_ok=True)
    shutil.copy(source / SBOM, folder / sbom_name(release, platform))
    command = ["soaigctl", "plugin", "pack", "--key", key, "--platform", platform]
    command += ["--url", f"{RELEASES}/{release}", "--output", folder, source]
    return json.loads(subprocess.run(command, check=True, capture_output=True, text=True).stdout)


def archive_of(release, platform):
    """Name of the archive that compile writes, with the folder of a plugin for a platform."""
    return f"{release}-{platform.replace('/', '-')}.tar"


def compile_new(plugins, catalog, platform, output):
    """Builds the plugins that have a program, for the versions that are not published yet.
    It runs the code of the plugin: never give it the key."""
    published = {(p["name"], v["version"]) for p in catalog["plugins"] for v in p["versions"]}
    output.mkdir(parents=True, exist_ok=True)
    for plugin in plugins:
        for version in plugin["versions"]:
            if "build" not in plugin or (plugin["name"], version["version"]) in published:
                continue
            archive = output / archive_of(f"{plugin['name']}-{version['version']}", platform)
            with tempfile.TemporaryDirectory() as source:
                fetch(plugin, version, source)
                command = ["docker", "buildx", "build", "--platform", platform, "--file", Path(source, plugin["build"]["file"])]
                # The tar then has the SBOM, which write_sbom completes.
                command += ["--sbom=true", "--target", plugin["build"]["target"], "--output", f"type=tar,dest={archive}", source]
                subprocess.run(command, check=True)


def pack_compiled(manifest, release, key, compiled, output, describe):
    """Makes one package for each platform, from what compile wrote."""
    packages = []
    for platform in PLATFORMS:
        archive = compiled / archive_of(release, platform)
        if not archive.is_file():
            raise Refused(f"{release}: not compiled for {platform}")
        with tempfile.TemporaryDirectory() as folder, tarfile.open(archive) as content:
            content.extractall(folder, filter="data")
            if (Path(folder) / "plugin.yaml").read_text() != manifest:
                raise Refused(f"{release}: the plugin.yaml for {platform} is not the one of the commit")
            describe(Path(folder), platform)
            packages.append(pack(Path(folder), release, platform, key, output))
    return packages


def read_logo(folder, label):
    """Returns the drawing of a plugin, that Soaig accepts under the same conditions."""
    file = folder / "logo.svg"
    if not file.is_file():
        raise Refused(f"{label}: no logo.svg")
    if file.stat().st_size > LOGO_MAX_SIZE:
        raise Refused(f"{label}: logo.svg is larger than {LOGO_MAX_SIZE // 1024} KiB")
    text = file.read_text()
    try:
        root = ElementTree.fromstring(text).tag
    except ElementTree.ParseError:
        root = None
    if root != "{http://www.w3.org/2000/svg}svg":
        raise Refused(f"{label}: logo.svg is not an SVG image, or lacks its namespace")
    return text


def publish(plugin, version, key, compiled, output):
    """Builds a version. Returns what its folder says of the plugin, and the version."""
    label = f"{plugin['name']} {version['version']}"
    release = f"{plugin['name']}-{version['version']}"
    with tempfile.TemporaryDirectory() as source:
        fetch(plugin, version, source)
        folder = Path(source, plugin["path"])
        text = (folder / "plugin.yaml").read_text()
        manifest = yaml.safe_load(text)
        for field in ("name", "version"):
            declared = plugin["name"] if field == "name" else version["version"]
            if str(manifest.get(field)) != declared:
                raise Refused(f"{label}: plugin.yaml has the {field} {manifest.get(field)}")
        missing = [field for field in ("summary", "description", "category", "author", "soaig") if not manifest.get(field)]
        if missing:
            raise Refused(f"{label}: plugin.yaml has no {', '.join(missing)}")
        if not manifest.get("issues", "https://").startswith("https://"):
            raise Refused(f"{label}: issues of plugin.yaml must start with https://")
        manifest["logo"] = read_logo(folder, label)
        describe = partial(write_sbom, plugin=plugin, version=version, release=release, created=commit_date(source))
        if "build" in plugin:
            packages = pack_compiled(text, release, key, compiled, output, lambda folder, platform: describe(folder, platform=platform))
        else:
            describe(folder, platform="any")
            packages = [pack(folder, release, "any", key, output)]
    entry = {
        "version": version["version"],
        "soaig": manifest["soaig"],
        "commit": version["commit"],
        "path": plugin["path"],
        "packages": packages,
    }
    return manifest, entry


def build(plugins, catalog, key, compiled, output):
    """Returns the catalog with every version of plugins.yaml."""
    published = {plugin["name"]: plugin for plugin in catalog["plugins"]}
    names = [plugin["name"] for plugin in plugins]
    twice = {name for name in names if names.count(name) > 1}
    if twice:
        raise Refused(f"listed twice: {', '.join(sorted(twice))}")
    gone = published.keys() - set(names)
    if gone:
        raise Refused(f"a published plugin never leaves the list: {', '.join(sorted(gone))}")
    result = [merge(plugin, published.get(plugin["name"]), key, compiled, output) for plugin in plugins]
    return catalog | {"plugins": sorted(result, key=lambda plugin: plugin["name"])}


def merge(plugin, published, key, compiled, output):
    """Returns the entry of a plugin: a published version stays as it is."""
    known = {version["version"]: version for version in published["versions"]} if published else {}
    gone = known.keys() - {version["version"] for version in plugin["versions"]}
    if gone:
        raise Refused(f"{plugin['name']}: a published version never leaves the list: {', '.join(sorted(gone))}")
    about, versions = published, []
    for index, version in enumerate(plugin["versions"]):
        entry = known.get(version["version"])
        if entry is None:
            manifest, entry = publish(plugin, version, key, compiled, output)
            if index == 0:
                about = manifest
        elif entry["commit"] != version["commit"]:
            raise Refused(f"{plugin['name']} {version['version']}: a published version never changes")
        # What can be said later of a version that does not change.
        notes = {field: version[field] for field in ("repository", "withdrawn") if field in version}
        versions.append({k: v for k, v in entry.items() if k not in ("repository", "withdrawn")} | notes)
    return {
        "name": plugin["name"],
        "summary": about["summary"],
        # A plugin whose versions are all older than these fields has none of them.
        **{field: about[field] for field in ("description", "issues", "logo") if about.get(field)},
        "category": about["category"],
        "author": about["author"],
        "license": plugin["license"],
        "repository": plugin["repository"],
        "versions": versions,
    }


def verify(catalog, key):
    """Checks the size, the SHA-256 and the signature of each package."""
    for plugin in catalog["plugins"]:
        for version in plugin["versions"]:
            for package in version["packages"]:
                label = f"{plugin['name']} {version['version']} {package['platform']}"
                # The schema only accepts the address of a release on GitHub.
                with urllib.request.urlopen(package["url"], timeout=60) as response:
                    content = response.read()
                digest = hashlib.sha256(content).hexdigest()
                if (len(content), digest) != (package["size"], package["sha256"]):
                    raise Refused(f"{label}: the package is not the one of the catalog")
                lines = ["soaig-plugin/v1", plugin["name"], version["version"], package["platform"], digest, ""]
                try:
                    key.verify(base64.b64decode(package["signature"]), "\n".join(lines).encode())
                except InvalidSignature:
                    raise Refused(f"{label}: the signature is not valid") from None
                print(f"ok: {label}")


def main():
    parser = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    commands = parser.add_subparsers(dest="command", required=True)
    for name in ("compile", "build", "verify"):
        command = commands.add_parser(name)
        if name == "compile":
            command.add_argument("--platform", choices=PLATFORMS, required=True)
        else:
            command.add_argument("--key", type=Path, required=True)
        command.add_argument("--plugins", type=Path, default="plugins.yaml")
        command.add_argument("--catalog", type=Path, default="marketplace.json")
        if name != "verify":
            command.add_argument("--output", type=Path, required=True)
        if name == "build":
            command.add_argument("--compiled", type=Path, default="compiled", help="folder that compile wrote")
            command.add_argument("--owner", default="", help="start of the addresses that this key may sign")
    options = parser.parse_args()
    catalog = json.loads(options.catalog.read_text())
    try:
        if options.command == "verify":
            verify(catalog, load_pem_public_key(options.key.read_bytes()))
            return
        plugins = yaml.safe_load(options.plugins.read_text())["plugins"]
        if options.command == "compile":
            compile_new(plugins, catalog, options.platform, options.output.resolve())
            return
        strangers = [
            plugin["name"]
            for plugin in plugins
            if not all(source.get("repository", options.owner).startswith(options.owner) for source in (plugin, *plugin["versions"]))
        ]
        if strangers:
            raise Refused(f"this key does not sign the plugins of others: {', '.join(strangers)}")
        result = build(plugins, catalog, options.key.resolve(), options.compiled, options.output.resolve())
    except Refused as error:
        sys.exit(f"refused: {error}")
    options.output.mkdir(parents=True, exist_ok=True)
    (options.output / "marketplace.json").write_text(json.dumps(result, indent=2, ensure_ascii=False) + "\n")


if __name__ == "__main__":
    main()
