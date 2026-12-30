import importlib.util
import pathlib
import unittest

SPEC = importlib.util.spec_from_file_location(
    "socl_x_time", pathlib.Path(__file__).with_name("socl-x-time.py")
)
MOD = importlib.util.module_from_spec(SPEC)
SPEC.loader.exec_module(MOD)


class TimeSyncTests(unittest.TestCase):
    def test_to_timeval_never_overflows_usec(self):
        for offset in (1.9999999, -1.9999999, 0.9999996, -0.9999996, 2.5, -2.5, 0.0):
            tv = MOD.to_timeval(offset)
            self.assertLess(abs(tv.usec), 1_000_000, f"overflow for {offset}: {tv.sec},{tv.usec}")
        tv_pos = MOD.to_timeval(1.9999999)
        self.assertEqual((tv_pos.sec, tv_pos.usec), (2, 0))
        tv_neg = MOD.to_timeval(-1.9999999)
        self.assertEqual((tv_neg.sec, tv_neg.usec), (-2, 0))

    def test_consensus_rejects_outliers_and_insufficient_samples(self):
        self.assertIsNone(MOD.consensus([1.0, 1.0, None, None]))
        self.assertIsNone(MOD.consensus([1.0, 3.0, 5.0, 7.0]))
        got = MOD.consensus([2.0, 2.1, 2.2, 20.0])
        self.assertAlmostEqual(got, 2.1, places=5)


if __name__ == "__main__":
    unittest.main()
