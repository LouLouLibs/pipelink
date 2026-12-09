# Example pipelink config in Nickel. Export with:
#   nickel export nickel/example.ncl --format toml > input.toml
let link_contracts = import "link_contracts.ncl" in
let
    Link = link_contracts.link,
    serialize_records = link_contracts.serialize_records
in

{
  STATION_TEMPS | Link = 'file {
    source = { file = "station_temps_2025.csv", directory = "/data/NOAA" },
    target = { directory = "./input/Weather" },
  },

  POPULATION | Link = 'files {
    source = {
      file = ["county_population.parquet", "county_demographics.parquet"],
      directory = "/data/Census/Population",
    },
    target = { directory = "./input/Census" },
    metadata = {
      generated_by = ["import_census.R"],
      description = "County population estimates",
    },
  },

  # a figure delivered into a paper kept in its own git repository: copy, not symlink
  MAIN_FIGURE | Link = 'file {
    source = { file = "main_result.pdf", directory = "/abs/project/img" },
    target = { directory = "writing/img", mode = "copy" },
    metadata = { generated_by = ["src/figures.py"], used_by = "writing/paper.tex" },
  },

  HOLDINGS | Link = 'remote {
    source = { uri = "s3-remote:bucket/project/holdings.parquet", sha256 = "9db34bb6f836d8e7" },
    target = { directory = "input/Holdings" },
  },

  SHAPEFILES | Link = 'dir {
    source = { directory = "/data/Census/ShapeFiles" },
    target = { directory = "input/ShapeFiles/Census" },
  },
}
|> serialize_records
