// SPDX-License-Identifier: MIT
pragma solidity ^0.8.24;

import {Test} from "forge-std/Test.sol";
import {Ownable} from "@openzeppelin/contracts/access/Ownable.sol";
import {BatchSweep} from "../src/BatchSweep.sol";
import {MockERC20} from "../src/MockERC20.sol";

contract BatchSweepTest is Test {
    BatchSweep sweep;
    MockERC20 token;

    address owner = makeAddr("owner");
    address operator = makeAddr("operator");
    address sweepTarget = makeAddr("sweepTarget");
    address depositor1 = makeAddr("depositor1");
    address depositor2 = makeAddr("depositor2");
    address depositor3 = makeAddr("depositor3");
    address attacker = makeAddr("attacker");

    uint256 constant D1_AMT = 100e18;
    uint256 constant D2_AMT = 250e18;
    uint256 constant D3_AMT = 50e18;

    function setUp() public {
        token = new MockERC20("TokenA", "TKA", owner);
        sweep = new BatchSweep(owner, sweepTarget);

        vm.startPrank(owner);
        token.mint(depositor1, D1_AMT);
        token.mint(depositor2, D2_AMT);
        token.mint(depositor3, D3_AMT);
        sweep.setOperator(operator, true);
        vm.stopPrank();
    }

    function _approveAndPrank(address depositor, uint256 amount) internal {
        vm.startPrank(depositor);
        token.approve(address(sweep), amount);
        vm.stopPrank();
    }

    function _batchId(address[] memory froms, uint256[] memory amounts) internal pure returns (bytes32) {
        return keccak256(abi.encode(froms, amounts)); // 链下同批重试 → 同 batchId
    }

    function _sweep(address[] memory froms, uint256[] memory amounts) internal returns (uint256) {
        vm.prank(operator);
        return sweep.batchSweepToken(_batchId(froms, amounts), address(token), froms, amounts);
    }

    // ---------- 权限：owner 侧 ----------

    function test_OwnerCanGrantAndRevokeOperator() public {
        assertTrue(sweep.operators(operator));
        vm.prank(owner);
        sweep.setOperator(operator, false);
        assertFalse(sweep.operators(operator));
    }

    function test_RevertWhen_NonOwnerSetsOperator() public {
        vm.prank(attacker);
        vm.expectRevert(abi.encodeWithSelector(Ownable.OwnableUnauthorizedAccount.selector, attacker));
        sweep.setOperator(attacker, true);
    }

    function test_RevertWhen_NonOwnerSetsSweepTarget() public {
        vm.prank(operator); // 连 operator 也不能改归集地址
        vm.expectRevert(abi.encodeWithSelector(Ownable.OwnableUnauthorizedAccount.selector, operator));
        sweep.setSweepTarget(attacker);
    }

    function test_OwnerCanChangeSweepTarget() public {
        address newTarget = makeAddr("newTarget");
        vm.prank(owner);
        vm.expectEmit(true, true, false, false);
        emit BatchSweep.SweepTargetUpdated(sweepTarget, newTarget);
        sweep.setSweepTarget(newTarget);
        assertEq(sweep.sweepTarget(), newTarget);
    }

    function test_RevertWhen_SetSweepTargetZero() public {
        vm.prank(owner);
        vm.expectRevert(BatchSweep.ZeroAddress.selector);
        sweep.setSweepTarget(address(0));
    }

    // ---------- 批量归集（= 批量转账）----------

    function test_BatchSweepMultiDepositors() public {
        _approveAndPrank(depositor1, D1_AMT);
        _approveAndPrank(depositor2, D2_AMT);
        _approveAndPrank(depositor3, D3_AMT);

        address[] memory froms = new address[](3);
        uint256[] memory amounts = new uint256[](3);
        froms[0] = depositor1;
        froms[1] = depositor2;
        froms[2] = depositor3;
        amounts[0] = D1_AMT;
        amounts[1] = D2_AMT;
        amounts[2] = D3_AMT;

        vm.expectEmit(true, true, true, true);
        emit BatchSweep.BatchSwept(_batchId(froms, amounts), address(token), D1_AMT + D2_AMT + D3_AMT, 3, operator);
        uint256 swept = _sweep(froms, amounts);

        assertEq(swept, D1_AMT + D2_AMT + D3_AMT);
        assertEq(token.balanceOf(sweepTarget), D1_AMT + D2_AMT + D3_AMT);
        assertEq(token.balanceOf(depositor1), 0);
        assertEq(token.balanceOf(depositor2), 0);
        assertEq(token.balanceOf(depositor3), 0);
    }

    function test_SweepUsesContractSweepTargetNotCallerChoice() public {
        // operator 无法把资金转到自己指定的地址 —— 出口只有合约内的 sweepTarget
        _approveAndPrank(depositor1, D1_AMT);
        address[] memory froms = new address[](1);
        uint256[] memory amounts = new uint256[](1);
        froms[0] = depositor1;
        amounts[0] = D1_AMT;

        _sweep(froms, amounts);
        assertEq(token.balanceOf(sweepTarget), D1_AMT);
        assertEq(token.balanceOf(operator), 0);
    }

    function test_SweepTargetChangeAffectsFutureSweeps() public {
        address newTarget = makeAddr("newTarget");
        vm.prank(owner);
        sweep.setSweepTarget(newTarget);

        _approveAndPrank(depositor1, D1_AMT);
        address[] memory froms = new address[](1);
        uint256[] memory amounts = new uint256[](1);
        froms[0] = depositor1;
        amounts[0] = D1_AMT;
        _sweep(froms, amounts);

        assertEq(token.balanceOf(newTarget), D1_AMT);
        assertEq(token.balanceOf(sweepTarget), 0);
    }

    function test_BatchSweepSkipsZeroAmounts() public {
        _approveAndPrank(depositor1, D1_AMT);
        _approveAndPrank(depositor2, D2_AMT);
        address[] memory froms = new address[](2);
        uint256[] memory amounts = new uint256[](2);
        froms[0] = depositor1;
        froms[1] = depositor2;
        amounts[0] = 0; // 空额跳过，不 revert
        amounts[1] = D2_AMT;
        assertEq(_sweep(froms, amounts), D2_AMT);
        assertEq(token.balanceOf(depositor1), D1_AMT);
        assertEq(token.balanceOf(sweepTarget), D2_AMT);
    }

    function test_RevertWhen_CallerIsNotOperator() public {
        _approveAndPrank(depositor1, D1_AMT);
        address[] memory froms = new address[](1);
        uint256[] memory amounts = new uint256[](1);
        froms[0] = depositor1;
        amounts[0] = D1_AMT;

        vm.prank(attacker);
        vm.expectRevert(BatchSweep.NotOperator.selector);
        sweep.batchSweepToken(keccak256("neg"), address(token), froms, amounts);

        vm.prank(owner); // owner 也不自动是 operator（白名单制）
        vm.expectRevert(BatchSweep.NotOperator.selector);
        sweep.batchSweepToken(keccak256("neg"), address(token), froms, amounts);
    }

    function test_RevertWhen_RevokedOperatorSweeps() public {
        vm.prank(owner);
        sweep.setOperator(operator, false);
        _approveAndPrank(depositor1, D1_AMT);
        address[] memory froms = new address[](1);
        uint256[] memory amounts = new uint256[](1);
        froms[0] = depositor1;
        amounts[0] = D1_AMT;
        vm.prank(operator);
        vm.expectRevert(BatchSweep.NotOperator.selector);
        sweep.batchSweepToken(keccak256("neg"), address(token), froms, amounts);
    }

    function test_RevertWhen_LengthMismatch() public {
        address[] memory froms = new address[](2);
        uint256[] memory amounts = new uint256[](1);
        vm.prank(operator);
        vm.expectRevert(BatchSweep.LengthMismatch.selector);
        sweep.batchSweepToken(keccak256("lm"), address(token), froms, amounts);
    }

    function test_RevertWhen_EmptyBatch() public {
        address[] memory froms;
        uint256[] memory amounts;
        vm.prank(operator);
        vm.expectRevert(BatchSweep.EmptyBatch.selector);
        sweep.batchSweepToken(keccak256("eb"), address(token), froms, amounts);
    }

    function test_RevertWhen_TooMany() public {
        uint256 n = sweep.MAX_BATCH() + 1;
        address[] memory froms = new address[](n);
        uint256[] memory amounts = new uint256[](n);
        vm.prank(operator);
        vm.expectRevert(abi.encodeWithSelector(BatchSweep.TooMany.selector, n));
        sweep.batchSweepToken(keccak256("toomany"), address(token), froms, amounts);
    }

    function test_RevertWhen_InsufficientAllowance() public {
        // 未 approve → SafeERC20 转账失败，整体 revert
        address[] memory froms = new address[](1);
        uint256[] memory amounts = new uint256[](1);
        froms[0] = depositor1;
        amounts[0] = D1_AMT;
        vm.prank(operator);
        vm.expectRevert();
        sweep.batchSweepToken(_batchId(froms, amounts), address(token), froms, amounts);
    }

    function testFuzz_BatchSweepExactBalances(uint256 a1, uint256 a2) public {
        a1 = bound(a1, 1, 1_000_000e18);
        a2 = bound(a2, 1, 1_000_000e18);
        vm.startPrank(owner);
        token.mint(depositor1, a1);
        token.mint(depositor2, a2);
        vm.stopPrank();
        _approveAndPrank(depositor1, a1);
        _approveAndPrank(depositor2, a2);

        address[] memory froms = new address[](2);
        uint256[] memory amounts = new uint256[](2);
        froms[0] = depositor1;
        froms[1] = depositor2;
        amounts[0] = a1;
        amounts[1] = a2;
        assertEq(_sweep(froms, amounts), a1 + a2);
        assertEq(token.balanceOf(sweepTarget), a1 + a2);
    }

    function test_RevertWhen_DuplicateBatchId() public {
        _approveAndPrank(depositor1, D1_AMT);
        address[] memory froms = new address[](1);
        uint256[] memory amounts = new uint256[](1);
        froms[0] = depositor1;
        amounts[0] = D1_AMT;
        assertEq(_sweep(froms, amounts), D1_AMT);

        bytes32 id = _batchId(froms, amounts);
        assertTrue(sweep.executedBatches(id));
        vm.prank(operator);
        vm.expectRevert(abi.encodeWithSelector(BatchSweep.AlreadyExecuted.selector, id));
        sweep.batchSweepToken(id, address(token), froms, amounts);
    }

    function test_DifferentBatchIdSameDepositorOK() public {
        // 不同 batchId 对同一地址再次归集是允许的（新入账后的正常第二轮）
        _approveAndPrank(depositor1, type(uint256).max);
        address[] memory froms = new address[](1);
        uint256[] memory amounts = new uint256[](1);
        froms[0] = depositor1;
        amounts[0] = D1_AMT;
        assertEq(_sweep(froms, amounts), D1_AMT);
        amounts[0] = D2_AMT; // 模拟第二次入账后再次归集（不同金额 → 不同 batchId）
        vm.prank(owner);
        token.mint(depositor1, D2_AMT);
        assertEq(_sweep(froms, amounts), D2_AMT);
    }

    // ---------- 批量加油 ----------

    function test_BatchFuelNative() public {
        address payable[] memory tos = new address payable[](2);
        uint256[] memory amounts = new uint256[](2);
        tos[0] = payable(depositor1);
        tos[1] = payable(depositor2);
        amounts[0] = 1e17;
        amounts[1] = 2e17;

        vm.deal(operator, 3e17);
        vm.prank(operator);
        sweep.batchFuelNative{value: 3e17}(tos, amounts);

        assertEq(depositor1.balance, 1e17);
        assertEq(depositor2.balance, 2e17);
        assertEq(address(sweep).balance, 0); // 即时转发不留存
    }

    function test_RevertWhen_FuelValueMismatch() public {
        address payable[] memory tos = new address payable[](1);
        uint256[] memory amounts = new uint256[](1);
        tos[0] = payable(depositor1);
        amounts[0] = 1e17;
        vm.deal(operator, 1e18);
        vm.prank(operator);
        vm.expectRevert(BatchSweep.ValueMismatch.selector);
        sweep.batchFuelNative{value: 5e16}(tos, amounts); // value < Σamounts
    }

    function test_RevertWhen_FuelByNonOperator() public {
        address payable[] memory tos = new address payable[](1);
        uint256[] memory amounts = new uint256[](1);
        tos[0] = payable(depositor1);
        amounts[0] = 1e17;
        vm.deal(attacker, 1e17);
        vm.prank(attacker);
        vm.expectRevert(BatchSweep.NotOperator.selector);
        sweep.batchFuelNative{value: 1e17}(tos, amounts);
    }

    function test_RevertWhen_FuelLengthMismatch() public {
        address payable[] memory tos = new address payable[](2);
        uint256[] memory amounts = new uint256[](1);
        vm.deal(operator, 1e18);
        vm.prank(operator);
        vm.expectRevert(BatchSweep.LengthMismatch.selector);
        sweep.batchFuelNative{value: 1e18}(tos, amounts);
    }

    // ---------- 构造参数 ----------

    function test_RevertWhen_ConstructorZeroTarget() public {
        vm.expectRevert(BatchSweep.ZeroAddress.selector);
        new BatchSweep(owner, address(0));
    }
}
