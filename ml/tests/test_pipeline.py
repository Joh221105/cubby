import io
import os
import sys
import tarfile
import tempfile
import unittest

HERE = os.path.dirname(os.path.abspath(__file__))
sys.path.insert(0, os.path.dirname(HERE))

from manifestml import extract, labels, sample, spam, splits, tree, views  # noqa: E402


def tarball(entries):
    buf = io.BytesIO()
    with tarfile.open(fileobj=buf, mode="w:gz", format=tarfile.PAX_FORMAT,
                      pax_headers={"comment": "a" * 40}) as tar:
        for name, kind, content in entries:
            m = tarfile.TarInfo(name)
            m.type = kind
            if kind == tarfile.REGTYPE:
                m.size = len(content)
                m.mode = 0o777
                tar.addfile(m, io.BytesIO(content))
            else:
                m.linkname = content
                tar.addfile(m)
    return buf.getvalue()


class TempDir(unittest.TestCase):
    def setUp(self):
        d = tempfile.TemporaryDirectory()
        self.addCleanup(d.cleanup)
        self.dir = d.name

    def repo(self, files, name="repo"):
        root = os.path.join(self.dir, name)
        for rel, content in files.items():
            path = os.path.join(root, rel)
            os.makedirs(os.path.dirname(path), exist_ok=True)
            with open(path, "w", encoding="utf-8") as f:
                f.write(content)
        return tree.Tree(root)


class Extract(TempDir):
    def test_hostile_archive(self):
        data = tarball([
            ("r-1/ok.txt", tarfile.REGTYPE, b"hi"),
            ("r-1/../../evil.txt", tarfile.REGTYPE, b"x"),
            ("/abs.txt", tarfile.REGTYPE, b"x"),
            ("r-1/link", tarfile.SYMTYPE, "/etc"),
            ("r-1/link/passwd", tarfile.REGTYPE, b"x"),
            ("r-1/hard", tarfile.LNKTYPE, "r-1/ok.txt"),
            ("r-1/.git/config", tarfile.REGTYPE, b"x"),
            ("r-1/ok.txt", tarfile.REGTYPE, b"replaced"),
            ("r-1/fifo", tarfile.FIFOTYPE, ""),
        ])
        dest = os.path.join(self.dir, "out")
        counts = extract.extract(data, dest)
        self.assertEqual(extract.list_files(dest), ["link/passwd", "ok.txt"])  # link is a real folder here
        self.assertFalse(os.path.islink(os.path.join(dest, "link")))
        with open(os.path.join(dest, "ok.txt")) as f:
            self.assertEqual(f.read(), "hi")
        self.assertEqual(os.stat(os.path.join(dest, "ok.txt")).st_mode & 0o777, 0o600)
        self.assertEqual(counts["links_skipped"], 2)
        self.assertFalse(os.path.exists(os.path.join(self.dir, "evil.txt")))
        self.assertEqual(extract.commit_sha(data), "a" * 40)

    def test_existing_links_are_not_followed(self):
        root, outside = os.path.join(self.dir, "root"), os.path.join(self.dir, "outside")
        os.mkdir(root)
        os.mkdir(outside)
        os.symlink(outside, os.path.join(root, "a"))
        self.assertFalse(extract.write_new(root, ["a", "f"], b"x"))
        self.assertEqual(os.listdir(outside), [])

    def test_truncated(self):
        data = tarball([("r/a", tarfile.REGTYPE, os.urandom(5000))])
        with self.assertRaises(extract.ExtractError):
            extract.extract(data[:2000], os.path.join(self.dir, "out"))


class Labels(TempDir):
    def test_sources_and_conflict(self):
        t = self.repo({
            "Dockerfile": "ARG V=3.11\nFROM python:${V}-slim\nWORKDIR /app\nCOPY . .\nEXPOSE 8501\n"
                          'CMD ["streamlit", "run", "app.py", \\\n  "--server.port=8501"]\n',
            "README.md": "# X\n\n```bash\npip install -r r.txt\nstreamlit run ui.py\n```\nOpen http://localhost:8502\n",
            "app.py": "import streamlit\n", "ui.py": "import streamlit\n",
        })
        out = labels.label(t)
        l = out["labels"]
        self.assertEqual(l["command"]["value"], "streamlit app.py ")
        self.assertEqual(l["command"]["acceptable"], ["streamlit app.py ", "streamlit ui.py "])
        self.assertTrue(l["command"]["conflict"])
        self.assertEqual(l["command"]["sources"], ["dockerfile", "readme"])
        self.assertEqual(l["runtime_version"]["value"], "python 3.11")
        self.assertEqual(l["launch_type"]["value"], "web-server")
        self.assertEqual(l["port_handling"]["value"], "flag")
        self.assertEqual(out["withheld"], ["Dockerfile", "README.md"])

    def test_package_json_is_leaky_only_when_alone(self):
        files = {"package.json": '{"scripts": {"start": "node server.js"}, "engines": {"node": ">=18"}}', "server.js": ""}
        l = labels.label(self.repo(files))["labels"]
        self.assertEqual(l["command"]["group"], "leaky")
        self.assertEqual(l["runtime_version"]["group"], "leaky")
        files["README.md"] = "```sh\n$ npm start\n```\n"
        l = labels.label(self.repo(files, "two"))["labels"]
        self.assertEqual(l["command"]["group"], "script")
        self.assertEqual(l["command"]["value"], "node server.js ")

    def test_library_readme_is_about_another_project(self):
        files = {"setup.py": 'setup(name="django-thing")', "manage.py": "", "README.md": "```\npip install django_thing\npython manage.py runserver\n```\n"}
        out = labels.label(self.repo(files))
        self.assertTrue(out["library"])
        self.assertNotIn("command", out["labels"])
        files["README.md"] = "```\npip install -r r.txt\npython manage.py runserver\n```\n"
        self.assertIn("command", labels.label(self.repo(files, "two"))["labels"])
        pkg = {"package.json": '{"name": "@x/lib", "scripts": {"dev": "vite"}}', "README.md": "`npm i -D @x/lib`\n```\nnpm run dev\n```\n"}
        self.assertTrue(labels.label(self.repo(pkg, "three"))["library"])

    def test_server_and_script_are_both_kept(self):
        t = self.repo({"api.py": "app = FastAPI()\n", "ui.py": "demo.launch()\n", "seed.py": "",
                       "README.md": "```\npython seed.py\npython ui.py\nuvicorn api:app\n```\n"})
        out = labels.label(t)
        self.assertEqual(out["labels"]["command"]["acceptable"], ["asgi api.py ", "python ui.py "])
        self.assertTrue(out["multi_service"])

    def test_nginx_port_is_not_the_apps(self):
        t = self.repo({"Dockerfile": "FROM node:20 AS b\nFROM nginx\nEXPOSE 80\n", "server.js": "", "package.json": "{}",
                       "README.md": "```\nnode server.js\n```\n"})
        self.assertNotIn("launch_type", labels.label(t)["labels"])
        self.assertFalse(labels.label(t)["multi_service"])

    def test_start_script_and_nested_docker_context(self):
        t = self.repo({"backend/Dockerfile": "FROM python:3.12\nCMD [\"./run.sh\"]\n",
                       "backend/run.sh": "#!/bin/sh\nexec uvicorn main:app --port $PORT\n", "backend/main.py": ""})
        out = labels.label(t)
        self.assertEqual(out["labels"]["command"]["value"], "asgi backend/main.py ")
        self.assertIn("backend/run.sh", out["withheld"])

    def test_readme_cd_and_spaces_front_matter(self):
        t = self.repo({"README.md": "---\nsdk: gradio\napp_file: demo.py\npython_version: 3.10\n---\n", "demo.py": ""})
        l = labels.label(t)["labels"]
        self.assertEqual(l["command"]["value"], "python demo.py ")
        self.assertEqual(l["runtime_version"]["value"], "python 3.10")
        t = self.repo({"README.md": "```\ngit clone x\ncd x\ncd api\nflask run\n```\n", "api/app.py": ""}, "two")
        self.assertEqual(labels.label(t)["labels"]["command"]["value"], "flask api/app.py ")

    def test_static(self):
        t = self.repo({"index.html": "", "README.md": "Just open `index.html` in a browser.\n"})
        l = labels.label(t)["labels"]
        self.assertEqual((l["runtime_kind"]["value"], l["launch_type"]["value"]), ("static", "static-site"))
        self.assertEqual(labels.label(self.repo({"index.html": ""}, "two"))["labels"], {})


class Views(TempDir):
    def test_withheld(self):
        t = self.repo({"Makefile": "x", "run.bat": "x", ".github/workflows/a.yml": "x", "render.yaml": "x", "notes.txt": "x",
                       ".devcontainer/devcontainer.json": "x", "Dockerfile": "x", "docker-compose.yml": "x", "Procfile": "x", "README.md": "# Name\n\n`npm start`\n",
                       "docs/run.md": "x", "package.json": '{"scripts": {"start": "x"}, "engines": {"node": "1"}, "name": "n"}',
                       "web/package.json": "broken", "go.sh": "x", "app.py": "x", "requirements.txt": "x"})
        dest = os.path.join(self.dir, "blind")
        views.build(t.root, dest, ["go.sh"])
        b = tree.Tree(dest)
        self.assertEqual(b.files, ["README.md", "app.py", "package.json", "requirements.txt", "web/package.json"])
        self.assertEqual(b.text("README.md"), "# Name\n")
        self.assertEqual(b.json("package.json"), {"name": "n"})
        self.assertEqual(views.forbidden(dest), [])
        self.assertTrue(views.forbidden(t.root))

    def test_leaks(self):
        t = self.repo({"app/main.py": "# run with uvicorn app.main:app\n", "conf.yaml": "cmd: uvicorn app.main:app\n", "other.py": "import app\n"})
        self.assertEqual(views.leaks(t, "app/main.py"), [("app/main.py", True), ("conf.yaml", False)])


class Spam(TempDir):
    FLOW = "permissions:\n  contents: write\njobs:\n  a:\n    script: |\n      createOrUpdateFileContents(Math.random(), stamp)\n"

    def test_rules(self):
        self.assertEqual(spam.matched(self.repo({".github/workflows/x.yml": self.FLOW}, "a")), "fake activity workflow")
        self.assertEqual(spam.matched(self.repo({"README.md": "# Game ESP and aimbot\n"}, "b")), "cheat or crack lure")
        self.assertEqual(spam.matched(self.repo({"README.md": "# Roblox account generator\n"}, "c")), "cheat or crack lure")
        for i, title in enumerate(["# API token generator", "# Concrete defects", "# Model trainer", "# Password checker for Steam"]):
            self.assertIsNone(spam.matched(self.repo({"README.md": title + "\n"}, "ok%d" % i)))
        self.assertIsNone(spam.matched(self.repo({".github/workflows/x.yml": "run: git push\n"}, "d")))


class Splits(unittest.TestCase):
    ROWS = [{"repo": "o%d/r" % i, "stratum": "a" if i % 2 else "b"} for i in range(100)] + [{"repo": "O1/other", "stratum": "b"}]

    def test_owners_stay_together(self):
        got = splits.assign(self.ROWS)
        self.assertEqual(got, splits.assign(list(reversed(self.ROWS))))
        self.assertEqual(got["o1/r"], got["O1/other"])
        self.assertEqual(sorted(set(got.values())), ["dev", "test", "train"])

    def test_near_duplicates(self):
        a = set(range(100))
        prints = {"a/x": a, "b/x": set(range(5, 105)), "c/x": set(range(1000, 1100)), "d/empty": set(), "e/empty": set()}
        self.assertEqual([(x, y) for x, y, _ in splits.near_duplicates(prints)], [("a/x", "b/x")])

    def test_frozen_hash_notices_changes(self):
        row = {"repo": "a/b", "sha": "1", "tree_sha256": "2", "stratum": "s", "labels": {"x": 1}}
        self.assertNotEqual(splits.frozen([row])["sha256"], splits.frozen([dict(row, labels={"x": 2})])["sha256"])


class Sampling(unittest.TestCase):
    def test_order_is_seeded(self):
        rows = [{"repo": "o%d/r" % i, "query_stratum": "flask", "stars_bucket": "0..2"} for i in range(30)]
        rows.append({"repo": "x/awesome-flask", "query_stratum": "flask", "stars_bucket": "0..2"})
        a, b = sample.order(rows)["flask"], sample.order(list(reversed(rows)))["flask"]
        self.assertEqual(a, b)
        self.assertEqual(len(a), 30)


class CommittedData(unittest.TestCase):
    """The dataset in ml/data keeps its promises."""

    DATA = os.path.join(os.path.dirname(HERE), "data")

    def rows(self):
        import json
        path = os.path.join(self.DATA, "examples.jsonl")
        if not os.path.exists(path):
            self.skipTest("no dataset yet")
        with open(path, encoding="utf-8") as f:
            return [json.loads(line) for line in f]

    def test_no_owner_crosses_splits(self):
        seen = {}
        for r in self.rows():
            self.assertEqual(seen.setdefault(r["repo"].split("/")[0].lower(), r["split"]), r["split"])

    def test_test_split_is_frozen(self):
        import json
        path = os.path.join(self.DATA, "test_manifest.json")
        if not os.path.exists(path):
            self.skipTest("not frozen yet")
        with open(path) as f:
            want = json.load(f)
        now = splits.frozen([r for r in self.rows() if r["split"] == "test"])
        self.assertEqual((now["examples"], now["sha256"]), (want["examples"], want["sha256"]))


if __name__ == "__main__":
    unittest.main()
