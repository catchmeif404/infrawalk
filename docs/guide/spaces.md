# Design a change

To try editing safely, run the following from the repository root in a POSIX shell.

```bash
demo_dir="$(mktemp -d)"
cp -R examples/demo "$demo_dir/store"
infrawalk serve --edit "$demo_dir/store"
```

Open the full URL ending in `#token=…`. The browser keeps the token in that tab. Press `E` or **Edit**.
Changes save immediately. The changed-files button shows which files this session touched.

## Edit and compare

1. Select **+ Work space** and **Copy the current map** to compare against the current map.
   **Start empty** creates an independent drawing.
2. Drag a part onto a highlighted box or click the part and pick a destination. Rename it in the inspector.
3. Drag the **+** above a resource onto another, or choose **Connect**. Enter evidence, then pick the connection type to save.
4. Select **Compare** in the copied space. Review additions, removals and moves in the panel.
   Use ⌘Z or Ctrl+Z to undo a saved edit during the same server session.

## Read the demo comparison

![The demo moves Order worker to Batch cluster and replaces Session cache](../images/compare-en.png)

In this example the three additions are a cluster, a replacement cache and a connection. The old cache
is marked removed and the worker moves. A work space represents a design. Applying it to a cloud is outside infrawalk.

You can also create work spaces from the map directory with the CLI.

```bash
infrawalk space new "Split batch"
infrawalk space new "Greenfield" --from empty
infrawalk space list
```
